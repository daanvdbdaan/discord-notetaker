package mcp

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/daanvdbdaan/discord-notetaker/internal/session"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

func waitText(t *testing.T, s *Server, in WaitForSpeechInput) (text, cursor string) {
	t.Helper()
	res, err := s.handleWaitForSpeech(context.Background(), nil, &mcp.CallToolParamsFor[WaitForSpeechInput]{Arguments: in})
	require.NoError(t, err)
	out := res.Content[0].(*mcp.TextContent).Text
	i := strings.LastIndex(out, "cursor: ")
	require.GreaterOrEqual(t, i, 0)
	return out[:i], out[i+len("cursor: "):]
}

func TestWaitForSpeech(t *testing.T) {
	m := session.NewManager()
	s := &Server{sessions: m, userID: "42"}
	out, cursor := waitText(t, s, WaitForSpeechInput{TimeoutSeconds: 1})
	require.Contains(t, out, "Nothing new")
	require.Equal(t, "none:0", cursor)

	id, resumed := m.StartSession("g", "c")
	require.False(t, resumed)
	out, cursor = waitText(t, s, WaitForSpeechInput{Cursor: cursor})
	require.Equal(t, "NEW CALL STARTED\n", out)

	go func() {
		_ = m.AddTranscript(id, "42", "alice", "Make a spreadsheet")
		time.Sleep(time.Second)
		_ = m.AddTranscript(id, "7", "bob", "about the sales")
	}()
	out, cursor = waitText(t, s, WaitForSpeechInput{Cursor: cursor, TimeoutSeconds: 20})
	require.Contains(t, out, "OWNER alice: Make a spreadsheet")
	require.Contains(t, out, "OTHER bob: about the sales")
	require.Equal(t, id+":2", cursor)

	early, _ := waitText(t, s, WaitForSpeechInput{FromStart: true, TimeoutSeconds: 1})
	require.Contains(t, early, "spreadsheet")
	late, _ := waitText(t, s, WaitForSpeechInput{TimeoutSeconds: 1})
	require.Contains(t, late, "Nothing new")
}

func TestCallEndIsReportedOnce(t *testing.T) {
	m := session.NewManager()
	s := &Server{sessions: m}
	id, _ := m.StartSession("g", "c")
	require.NoError(t, m.EndSession(id))
	_, _, end := m.Latest()

	_, _, ok := s.nextEvent(position{session: id}, end.Add(time.Second), end.Add(time.Hour))
	require.False(t, ok, "a short absence does not end the call")
	out, pos, ok := s.nextEvent(position{session: id}, end.Add(callEndGrace), end.Add(time.Hour))
	require.True(t, ok)
	require.Equal(t, "CALL ENDED\n", out)
	_, _, ok = s.nextEvent(pos, end.Add(time.Minute), end.Add(time.Hour))
	require.False(t, ok)

	again, resumed := m.StartSession("g", "c")
	require.True(t, resumed)
	require.Equal(t, id, again)
}

// A call of three hours at a busy pace, read in parts by a client that sometimes stalls
func TestLongCallLosesNothing(t *testing.T) {
	const lines = 3 * 60 * 12 // one line every five seconds
	dir := t.TempDir()
	m, err := session.NewStoredManager(dir)
	require.NoError(t, err)
	s := &Server{sessions: m}
	id, _ := m.StartSession("g", "c")

	start := time.Now()
	seen, pos := 0, position{session: id}
	read := func(now time.Time) {
		for {
			out, next, ok := s.nextEvent(pos, now, now.Add(-time.Second))
			require.True(t, ok)
			pos = next
			if strings.HasPrefix(out, "Nothing new") {
				return
			}
			for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
				require.Contains(t, l, fmt.Sprintf("line %d.", seen))
				seen++
			}
		}
	}
	for i := 0; i < lines; i++ {
		require.NoError(t, m.AddTranscriptAt(id, "42", "alice", fmt.Sprintf("line %d.", i), start.Add(time.Duration(i)*5*time.Second)))
		if i%7 == 0 && (i < 500 || i > 1200) {
			read(time.Now())
		}
	}
	read(time.Now())
	require.Equal(t, lines, seen)

	// Everything is on disk too, without a clean shutdown
	again, err := session.NewStoredManager(dir)
	require.NoError(t, err)
	stored := again.TranscriptsSince(id, 0)
	require.Len(t, stored, lines)
	require.Equal(t, "line 2159.", stored[lines-1].Text)

	// And get_transcript returns it in parts
	total, offset := 0, 0
	server := &Server{sessions: again}
	for {
		res, err := server.handleGetTranscript(context.Background(), nil, &mcp.CallToolParamsFor[GetTranscriptInput]{Arguments: GetTranscriptInput{SessionID: id, Offset: offset}})
		require.NoError(t, err)
		text := res.Content[0].(*mcp.TextContent).Text
		n := strings.Count(text, ": line ")
		total += n
		offset += n
		if !strings.Contains(text, "more lines") {
			break
		}
	}
	require.Equal(t, lines, total)
}
