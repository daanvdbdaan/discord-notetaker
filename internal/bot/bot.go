package bot

import (
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Mihonarium/discordgo"
	"github.com/daanvdbdaan/discord-notetaker/internal/audio"
	"github.com/daanvdbdaan/discord-notetaker/internal/session"
	"github.com/sirupsen/logrus"
	davesession "github.com/thomas-vilte/dave-go/session"
)

// UserInfo stores user information for transcription
type UserInfo struct {
	UserID   string
	Username string
	Nickname string // Server-specific nickname if available
}

// VoiceBot manages Discord voice connections
type VoiceBot struct {
	// OnNewCall runs after the bot followed its user into a new call
	OnNewCall func()
	// OnUnheard runs when that user tags the bot while nobody listens
	OnUnheard func()

	discord           *discordgo.Session
	sessions          *session.Manager
	audioProcessor    audio.VoiceProcessor // Now uses interface for flexibility
	voiceConn         *discordgo.VoiceConnection
	followUserID      string                                    // User ID to follow
	autoFollow        bool                                      // Whether to auto-follow user
	simpleSSRCManager *SimpleSSRCManager                        // Simple deterministic SSRC mapping
	lastListen        atomic.Int64                              // When a client last asked for news
	currentVC         atomic.Pointer[discordgo.VoiceConnection] // For lookups that must not wait for mu
	sessionID         string                                    // Session of the current call
	resumed           bool                                      // Whether that session continues an earlier one
	inbox             Inbox                                     // Messages that mention the bot
	pausedChannelID   string                                    // Channel the bot was asked to leave while following
	followSignal      chan struct{}                             // Wakes the follow loop
	done              chan struct{}                             // Stops the follow loop
	closeOnce         sync.Once
	resolving         sync.Map // SSRCs whose user name is being looked up
	mu                sync.Mutex
}

// New creates a new VoiceBot instance
func New(token string, sessionManager *session.Manager, audioProcessor audio.VoiceProcessor) (*VoiceBot, error) {
	discord, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, fmt.Errorf("error creating Discord session: %w", err)
	}

	// Discord requires DAVE end-to-end encryption in voice channels
	discord.DAVESessionCreate = davesession.CreateFunc()

	bot := &VoiceBot{
		discord:           discord,
		sessions:          sessionManager,
		audioProcessor:    audioProcessor,
		simpleSSRCManager: NewSimpleSSRCManager(),
		followSignal:      make(chan struct{}, 1),
		done:              make(chan struct{}),
	}

	// Register handlers
	discord.AddHandler(bot.ready)
	discord.AddHandler(bot.voiceStateUpdate)
	discord.AddHandler(bot.messageCreate)
	// Note: voiceSpeakingUpdate must be registered on VoiceConnection, not Session

	// Discord includes the text of messages that mention the bot without the
	// privileged message content intent
	discord.Identify.Intents = discordgo.IntentsGuilds |
		discordgo.IntentsGuildVoiceStates |
		discordgo.IntentsGuildMessages

	return bot, nil
}

// Connect establishes connection to Discord
func (vb *VoiceBot) Connect() error {
	if err := vb.discord.Open(); err != nil {
		return err
	}
	go vb.followLoop()
	return nil
}

// Disconnect closes Discord connection
func (vb *VoiceBot) Disconnect() error {
	vb.closeOnce.Do(func() { close(vb.done) })
	vb.LeaveChannel()
	return vb.discord.Close()
}

// JoinChannel joins a voice channel
func (vb *VoiceBot) JoinChannel(guildID, channelID string) error {
	vb.mu.Lock()
	defer vb.mu.Unlock()

	vb.pausedChannelID = ""
	if vb.voiceConn != nil && vb.voiceConn.ChannelID == channelID && isReady(vb.voiceConn) {
		return nil
	}

	// Leave current channel if connected
	if vb.voiceConn != nil {
		if err := vb.voiceConn.Disconnect(); err != nil {
			logrus.WithError(err).Debug("Error disconnecting from previous channel")
		}
	}

	// Join new channel - muted but NOT deafened to receive voice
	vc, err := vb.discord.ChannelVoiceJoin(guildID, channelID, true, false)
	if err != nil {
		// The first handshake sometimes times out while Discord already shows the
		// bot in the channel. Leave properly and try once more.
		logrus.WithError(err).Warn("Voice connection failed, retrying once")
		if leaveErr := vb.discord.ChannelVoiceJoinManual(guildID, "", true, false); leaveErr != nil {
			logrus.WithError(leaveErr).Debug("Error leaving after failed voice connection")
		}
		time.Sleep(time.Second)
		vc, err = vb.discord.ChannelVoiceJoin(guildID, channelID, true, false)
	}
	if err != nil {
		if leaveErr := vb.discord.ChannelVoiceJoinManual(guildID, "", true, false); leaveErr != nil {
			logrus.WithError(leaveErr).Debug("Error leaving after failed voice connection")
		}
		vb.voiceConn = nil
		vb.currentVC.Store(nil)
		return fmt.Errorf("error joining voice channel: %w", err)
	}

	// Enable voice receive
	if err := vc.Speaking(false); err != nil {
		logrus.WithError(err).Debug("Error setting speaking state")
	}

	logrus.WithFields(logrus.Fields{
		"guild_id":   guildID,
		"channel_id": channelID,
		"receiving":  true,
	}).Debug("Voice connection established")

	vb.voiceConn = vc
	vb.currentVC.Store(vc)
	// Register voice speaking handler on the voice connection
	vc.AddHandler(vb.voiceSpeakingUpdate)
	logrus.WithField("handler_count", len(vc.OpusRecv)).Debug("Registered VoiceSpeakingUpdate handler on voice connection")

	// Try to listen for voice data to trigger speaking events
	go func() {
		// Small delay to let connection stabilize
		time.Sleep(500 * time.Millisecond)

		// Send speaking packet to potentially trigger events
		if err := vc.Speaking(true); err != nil {
			logrus.WithError(err).Debug("Error setting speaking flag")
		}
		time.Sleep(100 * time.Millisecond)
		if err := vc.Speaking(false); err != nil {
			logrus.WithError(err).Debug("Error unsetting speaking flag")
		}

		logrus.Debug("Triggered speaking state change to activate voice events")
	}()

	// Set channel context for simple SSRC manager
	vb.simpleSSRCManager.SetChannel(guildID, channelID)

	// Start a new session
	sessionID, resumed := vb.sessions.StartSession(guildID, channelID)
	vb.sessionID, vb.resumed = sessionID, resumed
	logrus.WithFields(logrus.Fields{
		"session_id": sessionID,
		"guild_id":   guildID,
		"channel_id": channelID,
	}).Info("Started voice session")

	// Important limitation: Users already speaking need to toggle their mic
	logrus.WithFields(logrus.Fields{
		"guild_id":   guildID,
		"channel_id": channelID,
	}).Warn("⚠️ Users currently speaking need to toggle mute/unmute once for identification (Discord API limitation)")

	// Start processing voice (pass bot as UserResolver)
	go vb.audioProcessor.ProcessVoiceReceive(vc, vb.sessions, sessionID, vb)

	return nil
}

// LeaveChannel leaves the current voice channel. While following, the bot stays
// away until the followed user leaves that channel or a new join is requested.
func (vb *VoiceBot) LeaveChannel() {
	vb.mu.Lock()
	defer vb.mu.Unlock()

	if vb.voiceConn != nil {
		vb.pausedChannelID = vb.voiceConn.ChannelID
	}
	vb.leaveLocked()
}

func (vb *VoiceBot) leaveLocked() {
	if vb.voiceConn != nil {
		if err := vb.voiceConn.Disconnect(); err != nil {
			logrus.WithError(err).Debug("Error disconnecting from voice channel")
		}
		vb.voiceConn = nil
		vb.currentVC.Store(nil)
		if vb.sessionID != "" {
			if err := vb.sessions.EndSession(vb.sessionID); err != nil {
				logrus.WithError(err).Debug("Error ending session")
			}
			vb.sessionID = ""
		}
		logrus.Info("Left voice channel")
	}

	// Clear simple SSRC manager state when leaving channel
	vb.simpleSSRCManager.Clear()
}

// FindUserVoiceChannel finds which voice channel a user is in
func (vb *VoiceBot) FindUserVoiceChannel(userID string) (guildID, channelID string, err error) {
	vb.discord.State.RLock()
	defer vb.discord.State.RUnlock()

	// Search across all guilds the bot is in
	for _, guild := range vb.discord.State.Guilds {
		// Skip nil guilds (shouldn't happen but defensive programming)
		if guild == nil {
			continue
		}
		for _, vs := range guild.VoiceStates {
			if vs != nil && vs.UserID == userID && vs.ChannelID != "" {
				return guild.ID, vs.ChannelID, nil
			}
		}
	}
	return "", "", fmt.Errorf("user %s is not in any voice channel", userID)
}

// JoinUserChannel joins the voice channel where the specified user is
func (vb *VoiceBot) JoinUserChannel(userID string) error {
	guildID, channelID, err := vb.FindUserVoiceChannel(userID)
	if err != nil {
		return err
	}

	logrus.WithFields(logrus.Fields{
		"user_id":    userID,
		"guild_id":   guildID,
		"channel_id": channelID,
	}).Info("Joining user's voice channel")

	return vb.JoinChannel(guildID, channelID)
}

// SetFollowUser sets the user to follow and enables/disables auto-follow
func (vb *VoiceBot) SetFollowUser(userID string, autoFollow bool) {
	vb.mu.Lock()
	defer vb.mu.Unlock()

	vb.followUserID = userID
	vb.autoFollow = autoFollow
	vb.pausedChannelID = ""
	vb.wakeFollowLoop()

	logrus.WithFields(logrus.Fields{
		"user_id":     userID,
		"auto_follow": autoFollow,
	}).Info("Follow settings updated")
}

// GetFollowStatus returns current follow settings
func (vb *VoiceBot) GetFollowStatus() (userID string, autoFollow bool) {
	vb.mu.Lock()
	defer vb.mu.Unlock()
	return vb.followUserID, vb.autoFollow
}

// GetStatus returns current bot status
func (vb *VoiceBot) GetStatus() map[string]interface{} {
	vb.mu.Lock()
	defer vb.mu.Unlock()

	// Check if state exists and has a session ID (indicates ready)
	connected := vb.discord.State != nil && vb.discord.State.SessionID != ""

	status := map[string]interface{}{
		"connected": connected,
		"inVoice":   vb.voiceConn != nil,
	}

	if vb.voiceConn != nil {
		status["guildID"] = vb.voiceConn.GuildID
		status["channelID"] = vb.voiceConn.ChannelID
	}

	return status
}

// Event handlers

func (vb *VoiceBot) ready(s *discordgo.Session, event *discordgo.Ready) {
	logrus.WithFields(logrus.Fields{
		"username":      s.State.User.Username,
		"discriminator": s.State.User.Discriminator,
	}).Info("Bot is ready")
}

func (vb *VoiceBot) voiceStateUpdate(s *discordgo.Session, vsu *discordgo.VoiceStateUpdate) {
	// Handle bot's own voice state updates
	if vsu.UserID == s.State.User.ID {
		logrus.WithField("channel_id", vsu.ChannelID).Debug("Bot voice state updated")
		return
	}

	vb.wakeFollowLoop()
}

func (vb *VoiceBot) voiceSpeakingUpdate(vc *discordgo.VoiceConnection, vsu *discordgo.VoiceSpeakingUpdate) {
	// CRITICAL: This is the ONLY deterministic way to map SSRCs to users
	logrus.WithFields(logrus.Fields{
		"user_id":  vsu.UserID,
		"ssrc":     vsu.SSRC,
		"speaking": vsu.Speaking,
	}).Info("🎤 VoiceSpeakingUpdate event received - This is the ONLY reliable SSRC mapping source")

	// Check for overflow before conversion
	if vsu.SSRC < 0 || vsu.SSRC > int(^uint32(0)) {
		logrus.WithField("ssrc", vsu.SSRC).Error("SSRC value out of uint32 range")
		return
	}

	ssrc := uint32(vsu.SSRC)

	// Try to get member from guild state first
	var username, nickname string
	if vb.voiceConn != nil && vb.voiceConn.GuildID != "" {
		member, err := vb.discord.State.Member(vb.voiceConn.GuildID, vsu.UserID)
		if err == nil && member != nil && member.User != nil {
			username = member.User.Username
			nickname = member.Nick
			if nickname == "" {
				nickname = username
			}
		} else {
			// If not in state, try fetching from API
			logrus.WithFields(logrus.Fields{
				"user_id":  vsu.UserID,
				"guild_id": vb.voiceConn.GuildID,
			}).Debug("Member not in state, fetching from API")

			member, err = vb.discord.GuildMember(vb.voiceConn.GuildID, vsu.UserID)
			if err == nil && member != nil && member.User != nil {
				username = member.User.Username
				nickname = member.Nick
				if nickname == "" {
					nickname = username
				}
			}
		}
	}

	// If we still couldn't get the username, try getting user directly
	if username == "" {
		user, err := vb.discord.User(vsu.UserID)
		if err == nil && user != nil {
			username = user.Username
			nickname = username // Use username as nickname if we don't have guild info
		}
	}

	// Last resort: use UserID but log it as a warning
	if username == "" {
		logrus.WithField("user_id", vsu.UserID).Warn("Could not resolve username for user, using ID as fallback")
		username = fmt.Sprintf("User-%s", vsu.UserID)
		nickname = username
	}

	// Register the mapping with the SIMPLE SSRC manager (deterministic approach)
	vb.simpleSSRCManager.MapSSRC(ssrc, vsu.UserID, username, nickname)

	action := "stopped"
	if vsu.Speaking {
		action = "started"
	}

	// Get current statistics
	stats := vb.simpleSSRCManager.GetStatistics()

	logrus.WithFields(logrus.Fields{
		"ssrc":           ssrc,
		"user_id":        vsu.UserID,
		"username":       username,
		"nickname":       nickname,
		"action":         action,
		"exact_mappings": stats["exact_mappings"],
		"method":         "deterministic",
	}).Info(fmt.Sprintf("✅ User %s speaking - SSRC mapped via VoiceSpeakingUpdate (DETERMINISTIC)", action))
}

// GetUserBySSRC returns user information for a given SSRC (implements UserResolver)
// DETERMINISTIC APPROACH: Only returns exact mappings from VoiceSpeakingUpdate events
func (vb *VoiceBot) GetUserBySSRC(ssrc uint32) (userID, username, nickname string) {
	userID, username, nickname = vb.simpleSSRCManager.GetUserBySSRC(ssrc)
	if userID != strconv.FormatUint(uint64(ssrc), 10) {
		return userID, username, nickname
	}

	// The voice connection also learns who sends which SSRC, including from
	// messages that arrive before our speaking handler is registered
	vc := vb.currentVC.Load()
	if vc == nil {
		return userID, username, nickname
	}
	known := vc.UserIDForSSRC(ssrc)
	if known == "" {
		return userID, username, nickname
	}
	if _, busy := vb.resolving.LoadOrStore(ssrc, true); !busy {
		go func() {
			defer vb.resolving.Delete(ssrc)
			vb.voiceSpeakingUpdate(vc, &discordgo.VoiceSpeakingUpdate{UserID: known, SSRC: int(ssrc), Speaking: true})
		}()
	}
	name := "User-" + known
	return known, name, name
}

// RegisterAudioPacket is called by the audio processor for each packet
// DETERMINISTIC APPROACH: We don't analyze packets to guess mappings
func (vb *VoiceBot) RegisterAudioPacket(ssrc uint32, packetSize int) {
	// No-op in deterministic approach - we only map via VoiceSpeakingUpdate events
	vb.simpleSSRCManager.RegisterAudioPacket(ssrc, packetSize)
}
