package main

import (
	"context"
	"flag"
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
)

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
	// Configure logrus
	logrus.SetFormatter(&logrus.TextFormatter{
		FullTimestamp: true,
	})

	// Set log level from environment
	logLevel := os.Getenv("LOG_LEVEL")
	switch strings.ToLower(logLevel) {
	case "debug":
		logrus.SetLevel(logrus.DebugLevel)
	case "warn", "warning":
		logrus.SetLevel(logrus.WarnLevel)
	case "error":
		logrus.SetLevel(logrus.ErrorLevel)
	default:
		logrus.SetLevel(logrus.InfoLevel)
	}

	if Token == "" {
		logrus.Fatal("Discord token is required. Use -token flag or DISCORD_TOKEN env var")
	}

	// Set up signal handling with context for graceful shutdown
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, os.Interrupt)
	defer cancel()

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

	// Create transcriber based on configuration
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

	// Always start MCP server - this is an MCP-first application
	mcpServer := mcp.NewServer(voiceBot, sessionManager, UserID, version)
	go func() {
		if err := mcpServer.Start(ctx); err != nil {
			logrus.WithError(err).Error("MCP server error")
		}
		// The client closed the connection, so leave Discord as well
		cancel()
	}()
	logrus.Info("MCP server started")

	// Connect to Discord
	err = voiceBot.Connect()
	if err != nil {
		logrus.WithError(err).Fatal("Error connecting to Discord")
	}
	defer func() {
		if err := voiceBot.Disconnect(); err != nil {
			logrus.WithError(err).Warn("Failed to disconnect voice bot")
		}
	}()
	logrus.Info("Connected to Discord")

	// Log user configuration if provided
	if UserID != "" {
		logrus.WithField("user_id", UserID).Info("Configured to follow user")
	}

	// Wait for context cancellation
	logrus.Info("Bot is running. Press CTRL-C to exit.")
	<-ctx.Done()

	logrus.Info("Shutting down gracefully...")
	// Deferred functions will handle cleanup
}
