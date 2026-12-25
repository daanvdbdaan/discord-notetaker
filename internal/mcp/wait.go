package mcp

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/daanvdbdaan/discord-notetaker/internal/bot"
	"github.com/daanvdbdaan/discord-notetaker/internal/session"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultWaitTimeout = 45 * time.Second
	maxWaitTimeout     = 50 * time.Second
	waitPollInterval   = 200 * time.Millisecond

	// A request often spans several segments, so return only after this pause
	speechPause = 4 * time.Second
	// Never hold back speech longer than this when nobody pauses
	maxSpeechHold = 25 * time.Second
	// A call counts as over only after this, because people drop out and return
	callEndGrace = 30 * time.Second
	// Lines per result, so catching up on a long call comes in parts
	maxWaitLines = 200
)

// WaitForSpeechInput represents the input for the wait_for_speech tool
type WaitForSpeechInput struct {
	Cursor         string `json:"cursor,omitempty"`
	FromStart      bool   `json:"fromStart,omitempty"`
	TimeoutSeconds int    `json:"timeoutSeconds,omitempty"`
}

// ReplyInput represents the input for the reply_in_discord tool
type ReplyInput struct {
	MessageID string `json:"messageId"`
	Text      string `json:"text"`
}

// position is how far a client has read: a session, a line in it, and whether
// the client already knows that the call ended.
type position struct {
	session string
	line    int
	ended   bool
}

func (p position) String() string {
	id := p.session
	if id == "" {
		id = "none"
	}
	s := fmt.Sprintf("%s:%d", id, p.line)
	if p.ended {
		s += ":ended"
	}
	return s
}

func parsePosition(cursor string) (position, error) {
	parts := strings.Split(cursor, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return position{}, fmt.Errorf("invalid cursor %q", cursor)
	}
	line, err := strconv.Atoi(parts[1])
	if err != nil || line < 0 {
		return position{}, fmt.Errorf("invalid cursor %q", cursor)
	}
	p := position{session: parts[0], line: line, ended: len(parts) == 3}
	if p.session == "none" {
		p.session = ""
	}
	return p, nil
}

func (s *Server) startPosition(in WaitForSpeechInput) (position, error) {
	if in.Cursor != "" {
		return parsePosition(in.Cursor)
	}
	id, lines, end := s.sessions.Latest()
	if end != nil && time.Since(*end) > callEndGrace {
		return position{session: id, line: lines, ended: true}, nil
	}
	if in.FromStart {
		return position{session: id}, nil
	}
	return position{session: id, line: lines}, nil
}

func (s *Server) handleWaitForSpeech(ctx context.Context, _ *mcp.ServerSession, params *mcp.CallToolParamsFor[WaitForSpeechInput]) (*mcp.CallToolResultFor[struct{}], error) {
	timeout := defaultWaitTimeout
	if n := params.Arguments.TimeoutSeconds; n > 0 {
		timeout = min(time.Duration(n)*time.Second, maxWaitTimeout)
	}
	pos, err := s.startPosition(params.Arguments)
	if err != nil {
		return nil, err
	}

	ticker := time.NewTicker(waitPollInterval)
	defer ticker.Stop()
	deadline := time.Now().Add(timeout)

	for {
		if text, next, ok := s.nextEvent(pos, time.Now(), deadline); ok {
			return textResult(text + "cursor: " + next.String()), nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
		}
	}
}

// nextEvent returns what the client should hear now, if anything
func (s *Server) nextEvent(pos position, now, deadline time.Time) (string, position, bool) {
	var b strings.Builder

	latest, _, end := s.sessions.Latest()
	lines := s.sessions.TranscriptsSince(pos.session, pos.line)
	newCall := latest != pos.session

	// First everything left of the call the client was following
	if newCall && len(lines) == 0 {
		if pos.session != "" && !pos.ended {
			b.WriteString("CALL ENDED\n")
		}
		b.WriteString("NEW CALL STARTED\n")
		pos = position{session: latest}
		return b.String(), pos, true
	}
	if len(lines) > maxWaitLines {
		lines = lines[:maxWaitLines]
	}

	var messages []bot.Message
	if s.bot != nil {
		messages = s.bot.TakeMessages()
	}
	over := !newCall && end != nil && !pos.ended && now.Sub(*end) >= callEndGrace && s.pending() == 0

	speak := false
	if n := len(lines); n > 0 {
		speak = n == maxWaitLines || newCall || over || len(messages) > 0 || now.After(deadline) ||
			now.Sub(lines[n-1].Received()) >= speechPause || now.Sub(lines[0].Received()) >= maxSpeechHold
	}
	if speak {
		s.writeSpeech(&b, lines)
		pos.line += len(lines)
		// Someone who speaks again after a pause continues the call
		pos.ended = pos.ended && end != nil
	}
	s.writeMessages(&b, messages)
	if over && len(s.sessions.TranscriptsSince(pos.session, pos.line)) == 0 {
		b.WriteString("CALL ENDED\n")
		pos.ended = true
	}
	if !newCall && end == nil {
		pos.ended = false
	}

	if b.Len() > 0 {
		return b.String(), pos, true
	}
	if now.After(deadline) {
		return "Nothing new.\n", pos, true
	}
	return "", pos, false
}

func (s *Server) pending() int {
	if s.bot == nil {
		return 0
	}
	return s.bot.Pending()
}

func (s *Server) role(userID string) string {
	if s.userID != "" && userID == s.userID {
		return "OWNER"
	}
	return "OTHER"
}

func (s *Server) writeSpeech(b *strings.Builder, lines []session.Transcript) {
	for _, line := range lines {
		fmt.Fprintf(b, "[%s] %s %s: %s\n", line.Timestamp.Format("15:04:05"), s.role(line.UserID), line.Username, line.Text)
	}
}

func (s *Server) writeMessages(b *strings.Builder, messages []bot.Message) {
	for _, m := range messages {
		fmt.Fprintf(b, "[%s] MESSAGE id=%s %s %s: %s\n", m.Time.Format("15:04:05"), m.ID, s.role(m.UserID), m.Username, m.Text)
	}
}

func (s *Server) handleReply(_ context.Context, _ *mcp.ServerSession, params *mcp.CallToolParamsFor[ReplyInput]) (*mcp.CallToolResultFor[struct{}], error) {
	if strings.TrimSpace(params.Arguments.Text) == "" {
		return nil, fmt.Errorf("text is empty")
	}
	if err := s.bot.Reply(params.Arguments.MessageID, params.Arguments.Text); err != nil {
		return nil, err
	}
	return textResult("Answer sent."), nil
}

func textResult(text string) *mcp.CallToolResultFor[struct{}] {
	return &mcp.CallToolResultFor[struct{}]{Content: []mcp.Content{&mcp.TextContent{Text: text}}}
}
