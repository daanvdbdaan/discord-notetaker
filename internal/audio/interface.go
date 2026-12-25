package audio

import (
	"github.com/Mihonarium/discordgo"
	"github.com/daanvdbdaan/discord-notetaker/internal/session"
)

// VoiceProcessor is the interface for audio processors
type VoiceProcessor interface {
	// ProcessVoiceReceive handles incoming voice packets
	ProcessVoiceReceive(vc *discordgo.VoiceConnection, sessionManager *session.Manager, activeSessionID string, userResolver UserResolver)
}

// Ensure the processor implements the interface
var _ VoiceProcessor = (*AsyncProcessor)(nil)
