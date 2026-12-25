// Package mcp offers the Discord bot to Claude as MCP tools
package mcp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/daanvdbdaan/discord-notetaker/internal/bot"
	"github.com/daanvdbdaan/discord-notetaker/internal/session"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/sirupsen/logrus"
)

// Lines per part, so a call of hours still fits in tool results
const transcriptPartSize = 400

var errNoUser = errors.New("no user ID configured, set DISCORD_USER_ID")

// Server wraps the MCP server with our Discord bot
type Server struct {
	mcpServer *mcp.Server
	bot       *bot.VoiceBot
	sessions  *session.Manager
	userID    string // The owner, whose channel the bot joins
}

// NewServer creates the MCP server with all its tools
func NewServer(voiceBot *bot.VoiceBot, sessionManager *session.Manager, userID, version string) *Server {
	s := &Server{
		mcpServer: mcp.NewServer(
			&mcp.Implementation{Name: "discord-notetaker", Version: version},
			&mcp.ServerOptions{Instructions: "Follow Discord voice calls live: transcripts, spoken requests and questions from chat. " +
				"Loop over wait_for_speech to listen."},
		),
		bot:      voiceBot,
		sessions: sessionManager,
		userID:   userID,
	}
	s.registerTools()
	return s
}

// Serve answers one client until it disconnects
func (s *Server) Serve(ctx context.Context, conn io.ReadWriteCloser) error {
	session, err := s.mcpServer.Connect(ctx, &mcp.IOTransport{Reader: conn, Writer: conn}, nil)
	if err != nil {
		return err
	}
	return session.Wait()
}

// Inputs of the tools. The jsonschema tags are what Claude reads.
type (
	emptyInput    struct{}
	followMeInput struct {
		Enabled bool `json:"enabled" jsonschema:"Whether to follow the user between voice channels"`
	}
	joinChannelInput struct {
		GuildID   string `json:"guildId" jsonschema:"Discord server ID"`
		ChannelID string `json:"channelId" jsonschema:"Discord voice channel ID"`
	}
	waitInput struct {
		Cursor         string `json:"cursor,omitempty" jsonschema:"Cursor from the previous wait_for_speech result"`
		FromStart      bool   `json:"fromStart,omitempty" jsonschema:"Without a cursor: also return what was said earlier in the current call (default false)"`
		TimeoutSeconds int    `json:"timeoutSeconds,omitempty" jsonschema:"How long to wait, 1 to 50 seconds (default 45)"`
	}
	replyInput struct {
		MessageID string `json:"messageId" jsonschema:"The id from the MESSAGE line"`
		Text      string `json:"text" jsonschema:"The answer. Discord markdown works"`
	}
	transcriptInput struct {
		SessionID string `json:"sessionId" jsonschema:"Session ID from list_sessions"`
		Offset    int    `json:"offset,omitempty" jsonschema:"Line to start at (default 0). Long calls come in parts and the result says which offset is next"`
	}
	exportInput struct {
		SessionID string `json:"sessionId" jsonschema:"Session ID from list_sessions"`
	}
)

// addTool registers a tool that answers with plain text
func addTool[In any](s *Server, name, description string, handle func(context.Context, In) (string, error)) {
	mcp.AddTool(s.mcpServer, &mcp.Tool{Name: name, Description: description},
		func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
			logrus.WithField("tool", name).Debug("Tool called")
			text, err := handle(ctx, in)
			if err != nil {
				return nil, nil, err
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
		})
}

func (s *Server) registerTools() {
	addTool(s, "wait_for_speech",
		"Wait until something new happens in Discord: speech in the voice channel (returned once the speaker pauses), "+
			"a chat message that mentions the bot, a new call or the end of the call. "+
			"Call it in a loop to follow a call live and pass the cursor from the previous result, so nothing is missed or repeated. "+
			"OWNER marks the configured user; OTHER marks everyone else. Answer a MESSAGE with reply_in_discord.",
		s.waitForSpeech)
	addTool(s, "reply_in_discord",
		"Answer a Discord chat message that mentioned the bot. Everyone in that channel can read the answer.",
		s.reply)
	addTool(s, "join_my_voice_channel", "Join the voice channel where the configured user is", s.joinMyChannel)
	addTool(s, "join_specific_channel", "Join a specific Discord voice channel by ID", s.joinChannel)
	addTool(s, "leave_voice_channel", "Leave the current voice channel", s.leave)
	addTool(s, "follow_me", "Turn following the configured user between voice channels on or off", s.followMe)
	addTool(s, "list_sessions", "List the calls that have a transcript, newest first", s.listSessions)
	addTool(s, "get_transcript", "Read the transcript of a call", s.getTranscript)
	addTool(s, "export_session", "Export a call to a JSON file in the exports folder", s.exportSession)
	addTool(s, "get_bot_status", "Check the connection to Discord and to the voice channel", s.status)
}

func (s *Server) joinMyChannel(context.Context, emptyInput) (string, error) {
	if s.userID == "" {
		return "", errNoUser
	}
	if err := s.bot.JoinUserChannel(s.userID); err != nil {
		return "", fmt.Errorf("could not join your channel: %w", err)
	}
	return "Joined your voice channel.", nil
}

func (s *Server) joinChannel(_ context.Context, in joinChannelInput) (string, error) {
	if err := s.bot.JoinChannel(in.GuildID, in.ChannelID); err != nil {
		return "", fmt.Errorf("could not join the channel: %w", err)
	}
	return "Joined the voice channel.", nil
}

func (s *Server) leave(context.Context, emptyInput) (string, error) {
	s.bot.LeaveChannel()
	return "Left the voice channel.", nil
}

func (s *Server) followMe(_ context.Context, in followMeInput) (string, error) {
	if s.userID == "" {
		return "", errNoUser
	}
	// The follow loop joins the user's channel
	s.bot.SetFollowUser(s.userID, in.Enabled)
	if !in.Enabled {
		return "Stopped following.", nil
	}
	return "Following you between voice channels.", nil
}

func (s *Server) listSessions(context.Context, emptyInput) (string, error) {
	sessions := s.sessions.ListSessions()
	if len(sessions) == 0 {
		return "No calls yet.", nil
	}
	var b strings.Builder
	for _, call := range sessions {
		end := "still going"
		if call.EndTime != nil {
			end = "ended " + call.EndTime.Format("15:04:05")
		}
		fmt.Fprintf(&b, "Session %s\n  Started %s, %s\n  Lines: %d\n",
			call.ID, call.StartTime.Format("2006-01-02 15:04:05"), end, len(call.Transcripts))
	}
	return b.String(), nil
}

func (s *Server) getTranscript(_ context.Context, in transcriptInput) (string, error) {
	call, err := s.sessions.GetSession(in.SessionID)
	if err != nil {
		return "", err
	}
	if in.Offset < 0 || in.Offset > len(call.Transcripts) {
		return "", fmt.Errorf("offset must be between 0 and %d", len(call.Transcripts))
	}
	lines := call.Transcripts[in.Offset:]
	remaining := max(len(lines)-transcriptPartSize, 0)
	lines = lines[:len(lines)-remaining]

	var b strings.Builder
	fmt.Fprintf(&b, "Session %s\nStarted: %s\n\n", call.ID, call.StartTime.Format("2006-01-02 15:04:05"))
	for _, line := range lines {
		fmt.Fprintf(&b, "[%s] %s: %s\n", line.Timestamp.Format("15:04:05"), line.Username, line.Text)
	}
	if remaining > 0 {
		fmt.Fprintf(&b, "\n%d more lines. Continue with offset %d.\n", remaining, in.Offset+len(lines))
	}
	return b.String(), nil
}

func (s *Server) exportSession(_ context.Context, in exportInput) (string, error) {
	file, err := s.sessions.ExportSession(in.SessionID)
	if err != nil {
		return "", err
	}
	return "Exported to " + file, nil
}

func (s *Server) status(context.Context, emptyInput) (string, error) {
	status := s.bot.GetStatus()
	following, enabled := s.bot.GetFollowStatus()

	var b strings.Builder
	fmt.Fprintf(&b, "Connected: %v\nIn Voice: %v\n", status["connected"], status["inVoice"])
	if status["inVoice"] == true {
		fmt.Fprintf(&b, "Guild ID: %v\nChannel ID: %v\n", status["guildID"], status["channelID"])
	}
	if enabled {
		fmt.Fprintf(&b, "Following user: %s\n", following)
	} else {
		b.WriteString("Following: off\n")
	}
	fmt.Fprintf(&b, "Speakers waiting for transcription: %d", s.bot.Pending())
	return b.String(), nil
}
