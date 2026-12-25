package bot

import (
	"strings"
	"testing"
	"time"

	"github.com/Mihonarium/discordgo"
	"github.com/stretchr/testify/require"
)

func TestInboxDelivery(t *testing.T) {
	var in Inbox
	now := time.Now()
	in.add(&Message{ID: "1", Text: "question", Time: now})
	require.Len(t, in.take(now), 1)
	require.Empty(t, in.take(now.Add(time.Minute)), "not twice at once")
	require.Len(t, in.take(now.Add(redeliverAfter)), 1, "once more when no answer came")
	require.Empty(t, in.take(now.Add(time.Hour)))
	require.Empty(t, in.unheard(now.Add(time.Hour), false))

	in.add(&Message{ID: "2", Time: now})
	require.Empty(t, in.unheard(now.Add(time.Second), true), "Claude may be busy for a moment")
	require.Len(t, in.unheard(now.Add(time.Second), false), 1)
	require.Empty(t, in.unheard(now.Add(3*unheardAfter), true))
	in.markAnswered("2")
	require.Empty(t, in.take(now))
}

func TestOnlyMentionsReachTheInbox(t *testing.T) {
	vb, err := New("x", nil, nil)
	require.NoError(t, err)
	me := &discordgo.User{ID: "9"}
	vb.discord.State.User = me
	vb.discord.Client.Timeout = time.Millisecond
	vb.discord.MaxRestRetries = 0
	send := func(id, text string, author *discordgo.User, mentions ...*discordgo.User) {
		vb.messageCreate(vb.discord, &discordgo.MessageCreate{Message: &discordgo.Message{ID: id, ChannelID: "c", Content: text, Author: author, Mentions: mentions}})
	}
	send("1", "just talking", &discordgo.User{ID: "42"})
	send("2", "<@9> what time is it", &discordgo.User{ID: "42", Username: "alice"}, me)
	send("3", "<@9> loop", &discordgo.User{ID: "8", Bot: true}, me)
	got := vb.TakeMessages()
	require.Len(t, got, 1)
	require.Equal(t, "what time is it", got[0].Text)
	require.Error(t, vb.Reply("1", "x"), "never answers uninvited")
}

func TestSplitMessage(t *testing.T) {
	text := strings.TrimSpace(strings.Repeat("word ", 1000))
	parts := splitMessage(text)
	require.Greater(t, len(parts), 2)
	for _, p := range parts {
		require.LessOrEqual(t, len([]rune(p)), maxMessageLength)
	}
	require.Equal(t, text, strings.Join(parts, " "))
}
