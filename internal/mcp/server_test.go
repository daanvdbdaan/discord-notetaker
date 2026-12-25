package mcp

import (
	"context"
	"testing"

	"github.com/daanvdbdaan/discord-notetaker/internal/bot"
	"github.com/daanvdbdaan/discord-notetaker/internal/session"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
)

// Talks to the server the way Claude does, over the MCP protocol
func connect(t *testing.T, userID string) (*session.Manager, *mcp.ClientSession) {
	t.Helper()
	sessions := session.NewManager()
	voiceBot, err := bot.New("dummy_token", sessions, nil)
	require.NoError(t, err)
	server := NewServer(voiceBot, sessions, userID, "test")

	clientSide, serverSide := mcp.NewInMemoryTransports()
	_, err = server.mcpServer.Connect(context.Background(), serverSide, nil)
	require.NoError(t, err)
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(context.Background(), clientSide, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return sessions, cs
}

func call(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tool, Arguments: args})
	require.NoError(t, err)
	require.Len(t, res.Content, 1)
	return res.Content[0].(*mcp.TextContent).Text, res.IsError
}

func TestToolsAreDescribed(t *testing.T) {
	_, cs := connect(t, "42")
	res, err := cs.ListTools(context.Background(), nil)
	require.NoError(t, err)
	names := map[string]bool{}
	for _, tool := range res.Tools {
		names[tool.Name] = true
		require.NotEmpty(t, tool.Description)
	}
	for _, name := range []string{"wait_for_speech", "reply_in_discord", "join_my_voice_channel", "join_specific_channel",
		"leave_voice_channel", "follow_me", "list_sessions", "get_transcript", "export_session", "get_bot_status"} {
		require.True(t, names[name], name)
	}
}

func TestReadingACall(t *testing.T) {
	sessions, cs := connect(t, "42")
	text, _ := call(t, cs, "list_sessions", nil)
	require.Contains(t, text, "No calls yet")

	id, _ := sessions.StartSession("g", "c")
	require.NoError(t, sessions.AddTranscript(id, "42", "alice", "hello there"))
	text, _ = call(t, cs, "list_sessions", nil)
	require.Contains(t, text, id)
	require.Contains(t, text, "Lines: 1")
	text, _ = call(t, cs, "get_transcript", map[string]any{"sessionId": id})
	require.Contains(t, text, "alice: hello there")
	text, _ = call(t, cs, "wait_for_speech", map[string]any{"fromStart": true, "timeoutSeconds": 1})
	require.Contains(t, text, "OWNER alice: hello there")
}

func TestErrorsReachTheClient(t *testing.T) {
	_, cs := connect(t, "")
	for tool, args := range map[string]map[string]any{
		"join_my_voice_channel": nil,
		"follow_me":             {"enabled": true},
		"get_transcript":        {"sessionId": "unknown"},
		"export_session":        {"sessionId": "unknown"},
		"reply_in_discord":      {"messageId": "1", "text": "hi"},
		"wait_for_speech":       {"cursor": "nonsense"},
	} {
		text, isError := call(t, cs, tool, args)
		require.True(t, isError, tool)
		require.NotEmpty(t, text)
	}
}

func TestStatusWithoutConnection(t *testing.T) {
	_, cs := connect(t, "42")
	text, isError := call(t, cs, "get_bot_status", nil)
	require.False(t, isError)
	require.Contains(t, text, "Connected: false")
	require.Contains(t, text, "In Voice: false")
}
