package bot

import (
	"testing"

	"github.com/Mihonarium/discordgo"
	"github.com/stretchr/testify/require"
)

func TestNextFollowAction(t *testing.T) {
	for _, c := range []struct {
		name, user, bot, paused string
		unready                 int
		want                    followAction
	}{
		{"user absent", "", "", "", 0, followNothing},
		{"user present at startup", "a", "", "", 0, followJoin},
		{"already there", "a", "a", "", 0, followNothing},
		{"user moved", "b", "a", "", 0, followJoin},
		{"user left", "", "a", "", 0, followLeave},
		{"bot was sent away", "a", "", "a", 0, followNothing},
		{"short hiccup", "a", "a", "", 1, followNothing},
		{"connection lost", "a", "a", "", maxUnreadyChecks, followJoin},
	} {
		t.Run(c.name, func(t *testing.T) {
			require.Equal(t, c.want, nextFollowAction(c.user, c.bot, c.paused, c.unready))
		})
	}
}

func TestLeavePausesUntilUserLeaves(t *testing.T) {
	vb, err := New("x", nil, nil)
	require.NoError(t, err)
	guild := &discordgo.Guild{ID: "g", VoiceStates: []*discordgo.VoiceState{{UserID: "u", ChannelID: "a"}}}
	vb.discord.State.Guilds = []*discordgo.Guild{guild}
	vb.SetFollowUser("u", true)
	vb.pausedChannelID = "a"

	unready := 0
	vb.followOnce(&unready, true)
	require.Equal(t, "a", vb.pausedChannelID)
	require.Nil(t, vb.voiceConn)

	guild.VoiceStates = nil
	vb.followOnce(&unready, true)
	require.Empty(t, vb.pausedChannelID)
}
