package main

import (
	"context"
	"flag"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/daanvdbdaan/discord-notetaker/internal/audio"
	"github.com/daanvdbdaan/discord-notetaker/internal/bot"
	"github.com/daanvdbdaan/discord-notetaker/internal/mcp"
	"github.com/daanvdbdaan/discord-notetaker/internal/session"
	"github.com/daanvdbdaan/discord-notetaker/internal/shared"
	"github.com/daanvdbdaan/discord-notetaker/pkg/transcriber"
	"github.com/joho/godotenv"
	"github.com/sirupsen/logrus"
)

// Set by the release build
var version = "dev"

var (
	Token           string
	UserID          string
	TranscriberType string
	WhisperModel    string

	background bool
	check      bool
)

// A restart of Claude Desktop is shorter than this, so the call goes on
const idleTime = 20 * time.Second

// useProgramDir makes an installation next to a .env file self-contained:
// settings, exports and the bin folder with whisper and ffmpeg are found
// wherever the MCP client starts the program from.
func useProgramDir() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dir := filepath.Dir(exe)
	if _, err := os.Stat(filepath.Join(dir, ".env")); err != nil {
		return
	}
	if err := os.Chdir(dir); err != nil {
		return
	}
	_ = os.Setenv("PATH", filepath.Join(dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func init() {
	useProgramDir()
	flag.StringVar(&Token, "token", "", "Discord Bot Token")
	flag.StringVar(&TranscriberType, "transcriber", "mock", "Transcriber type: whisper, or mock for testing")
	flag.StringVar(&WhisperModel, "whisper-model", "", "Path to Whisper model file (required for whisper transcriber)")
	flag.BoolVar(&background, "background", false, "Run the bot itself; clients start this when needed")
	flag.BoolVar(&check, "check", false, "Test the connection to Discord and stop")
	flag.Parse()

	// Load from environment
	if err := godotenv.Load(); err != nil {
		logrus.WithError(err).Debug("Error loading .env file, using environment variables")
	}
	if Token == "" {
		Token = os.Getenv("DISCORD_TOKEN")
	}
	UserID = os.Getenv("DISCORD_USER_ID")

	// Override transcriber from env if set
	if envTranscriber := os.Getenv("TRANSCRIBER_TYPE"); envTranscriber != "" {
		TranscriberType = envTranscriber
	}
	if envWhisperModel := os.Getenv("WHISPER_MODEL_PATH"); envWhisperModel != "" {
		WhisperModel = envWhisperModel
	}
}

func main() {
	setupLogging()
	if Token == "" {
		logrus.Fatal("Discord token is required. Use -token flag or DISCORD_TOKEN env var")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	defer cancel()

	switch {
	case check:
		checkConnection()
	case background:
		runBot(ctx)
	default:
		runClient()
	}
}

func setupLogging() {
	logrus.SetFormatter(&logrus.TextFormatter{FullTimestamp: true})
	level, err := logrus.ParseLevel(os.Getenv("LOG_LEVEL"))
	if err != nil {
		level = logrus.InfoLevel
	}
	logrus.SetLevel(level)
}

// checkConnection is what the installer runs to test the token
func checkConnection() {
	trans := newTranscriber()
	defer func() { _ = trans.Close() }()
	voiceBot, err := bot.New(Token, session.NewManager(), nil)
	if err != nil {
		logrus.WithError(err).Fatal("Error creating bot")
	}
	if err := voiceBot.Connect(); err != nil {
		logrus.WithError(err).Fatal("Error connecting to Discord")
	}
	logrus.Info("Connected to Discord")
	_ = voiceBot.Disconnect()
}

// runBot is the background process that all clients share
func runBot(ctx context.Context) {
	endpoint := shared.NewEndpoint(Token)
	listener, err := endpoint.Listen()
	if err != nil {
		logrus.WithError(err).Info("The bot already runs")
		return
	}
	logrus.WithField("version", version).Info("Bot starts")

	// Create session manager
	sessionManager := session.NewManager()
	if dir := os.Getenv("TRANSCRIPT_DIR"); dir != "" {
		stored, err := session.NewStoredManager(dir)
		if err != nil {
			logrus.WithError(err).Error("Transcripts are kept in memory only")
		} else {
			sessionManager = stored
		}
	}
	logrus.Debug("Session manager created")

	trans := newTranscriber()
	defer func() {
		if err := trans.Close(); err != nil {
			logrus.WithError(err).Warn("Failed to close transcriber")
		}
	}()

	// Create async audio processor with new pipeline
	processorConfig := audio.DefaultProcessorConfig()
	audioProcessor := audio.NewAsyncProcessor(trans, processorConfig)
	logrus.Debug("Async audio processor created with non-blocking pipeline")

	// Create bot
	voiceBot, err := bot.New(Token, sessionManager, audioProcessor)
	if err != nil {
		logrus.WithError(err).Fatal("Error creating bot")
	}
	logrus.Info("Discord bot created successfully")

	if prompt := os.Getenv("NEW_CALL_PROMPT"); prompt != "" {
		var last time.Time
		var mu sync.Mutex
		openChat := func() {
			mu.Lock()
			defer mu.Unlock()
			// A call and a message at the same moment need only one chat
			if time.Since(last) < 5*time.Minute {
				return
			}
			last = time.Now()
			go openClaudeChat(prompt)
		}
		voiceBot.OnNewCall = openChat
		voiceBot.OnUnheard = openChat
	}
	if strings.EqualFold(os.Getenv("AUTO_FOLLOW"), "true") && UserID != "" {
		voiceBot.SetFollowUser(UserID, true)
	}

	mcpServer := mcp.NewServer(voiceBot, sessionManager, UserID, version)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go connectToDiscord(ctx, voiceBot)

	endpoint.Serve(ctx, listener, idleTime, func(conn net.Conn) {
		logrus.Info("Client connected")
		if err := mcpServer.Serve(ctx, conn); err != nil {
			logrus.WithError(err).Debug("Client connection ended")
		}
		logrus.Info("Client disconnected")
	})

	logrus.Info("No clients left, leaving Discord")
	cancel()
	if err := voiceBot.Disconnect(); err != nil {
		logrus.WithError(err).Warn("Failed to disconnect voice bot")
	}
}

// connectToDiscord keeps trying, so a computer that starts without internet
// still gets its bot
func connectToDiscord(ctx context.Context, voiceBot *bot.VoiceBot) {
	for wait := 5 * time.Second; ; wait = min(2*wait, 2*time.Minute) {
		err := voiceBot.Connect()
		if err == nil {
			logrus.Info("Connected to Discord")
			return
		}
		logrus.WithError(err).WithField("retry_in", wait).Error("Error connecting to Discord")
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func newTranscriber() transcriber.Transcriber {
	var trans transcriber.Transcriber
	var err error
	switch strings.ToLower(TranscriberType) {
	case "whisper":
		if WhisperModel == "" {
			logrus.Fatal("Whisper model path is required when using whisper transcriber")
		}
		// Check if GPU support is enabled (default for whisper Docker images)
		if os.Getenv("WHISPER_USE_GPU") == "true" || os.Getenv("WHISPER_USE_GPU") == "" {
			// Try GPU transcriber first
			trans, err = transcriber.NewGPUWhisperTranscriber(WhisperModel)
			if err != nil {
				logrus.WithError(err).Warn("Failed to initialize GPU Whisper transcriber, falling back to CPU")
				trans, err = transcriber.NewWhisperTranscriber(WhisperModel)
				if err != nil {
					logrus.WithError(err).Fatal("Failed to initialize CPU Whisper transcriber")
				}
				logrus.WithField("model", WhisperModel).Info("Using CPU Whisper transcriber (fallback)")
			} else {
				logrus.WithField("model", WhisperModel).Info("Using GPU-accelerated Whisper transcriber")
			}
		} else {
			// Explicitly disabled GPU
			trans, err = transcriber.NewWhisperTranscriber(WhisperModel)
			if err != nil {
				logrus.WithError(err).Fatal("Failed to initialize Whisper transcriber")
			}
			logrus.WithField("model", WhisperModel).Info("Using CPU Whisper transcriber (GPU disabled)")
		}
	case "mock":
		fallthrough
	default:
		trans = &transcriber.MockTranscriber{}
		logrus.Info("Using mock transcriber")
	}
	return trans
}
