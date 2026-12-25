package bot

import (
	"time"

	"github.com/Mihonarium/discordgo"
	"github.com/sirupsen/logrus"
)

const (
	followCheckInterval = 5 * time.Second
	// The library reconnects by itself, so give it time before starting over
	maxUnreadyChecks = 4
)

type followAction int

const (
	followNothing followAction = iota
	followJoin
	followLeave
)

func isReady(vc *discordgo.VoiceConnection) bool {
	vc.RLock()
	defer vc.RUnlock()
	return vc.Ready
}

// nextFollowAction decides what brings the bot to the followed user.
// An empty channel means not in a voice channel.
func nextFollowAction(userChannel, botChannel, pausedChannel string, unreadyChecks int) followAction {
	switch {
	case userChannel == "" && botChannel != "":
		return followLeave
	case userChannel == "" || userChannel == pausedChannel:
		return followNothing
	case userChannel != botChannel || unreadyChecks >= maxUnreadyChecks:
		return followJoin
	default:
		return followNothing
	}
}

func (vb *VoiceBot) wakeFollowLoop() {
	select {
	case vb.followSignal <- struct{}{}:
	default:
	}
}

// followLoop keeps the bot with the followed user: at startup, when the user
// moves, and after a failed or lost voice connection.
func (vb *VoiceBot) followLoop() {
	ticker := time.NewTicker(followCheckInterval)
	defer ticker.Stop()

	unready := 0
	for {
		counting := false
		select {
		case <-vb.done:
			return
		case <-ticker.C:
			counting = true
			vb.reportUnheard()
		case <-vb.followSignal:
		}
		vb.followOnce(&unready, counting)
	}
}

func (vb *VoiceBot) followOnce(unready *int, counting bool) {
	vb.mu.Lock()
	userID, enabled := vb.followUserID, vb.autoFollow
	vb.mu.Unlock()
	if !enabled || userID == "" {
		return
	}
	guildID, userChannel, err := vb.FindUserVoiceChannel(userID)
	if err != nil {
		userChannel = ""
	}

	vb.mu.Lock()
	botChannel := ""
	if vb.voiceConn != nil {
		botChannel = vb.voiceConn.ChannelID
		if isReady(vb.voiceConn) {
			*unready = 0
		} else if counting {
			*unready++
		}
	}
	if userChannel != vb.pausedChannelID {
		vb.pausedChannelID = ""
	}
	if vb.voiceConn != nil {
		keepAwake()
	}
	action := nextFollowAction(userChannel, botChannel, vb.pausedChannelID, *unready)
	if action == followLeave {
		logrus.WithField("user_id", userID).Info("Followed user left voice, leaving channel")
		vb.leaveLocked()
	}
	vb.mu.Unlock()

	if action == followJoin {
		*unready = 0
		logrus.WithField("channel_id", userChannel).Info("Following user to voice channel")
		if err := vb.JoinChannel(guildID, userChannel); err != nil {
			logrus.WithError(err).Error("Failed to follow user, trying again shortly")
			return
		}
		vb.mu.Lock()
		joined := vb.voiceConn != nil
		vb.mu.Unlock()
		// Also after a short break: what counts is whether anyone listens
		if joined && !vb.listening(time.Now()) && vb.OnNewCall != nil {
			vb.OnNewCall()
		}
	}
}
