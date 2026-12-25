package audio

import (
	"bytes"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Mihonarium/discordgo"
	"github.com/daanvdbdaan/discord-notetaker/internal/session"
	"github.com/daanvdbdaan/discord-notetaker/pkg/transcriber"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"layeh.com/gopus"
)

type fixedResolver struct{}

func (fixedResolver) GetUserBySSRC(uint32) (string, string, string) { return "1", "alice", "alice" }
func (fixedResolver) RegisterAudioPacket(uint32, int)               {}

// One second of speech followed by no packets at all must still be transcribed.
func TestTrailingSpeechIsTranscribed(t *testing.T) {
	enc, err := gopus.NewEncoder(48000, 2, gopus.Voip)
	require.NoError(t, err)
	pcm := make([]int16, 960*2)
	for i := range pcm {
		pcm[i] = int16((i % 200) * 50)
	}

	sessions := session.NewManager()
	id := sessions.CreateSession("g", "c")
	p := NewAsyncProcessor(&transcriber.MockTranscriber{}, DefaultProcessorConfig())
	defer p.Stop()
	vc := &discordgo.VoiceConnection{OpusRecv: make(chan *discordgo.Packet, 100)}
	go p.ProcessVoiceReceive(vc, sessions, id, fixedResolver{})
	defer close(vc.OpusRecv)

	for i := 0; i < 50; i++ {
		opus, err := enc.Encode(pcm, 960, 4000)
		require.NoError(t, err)
		vc.OpusRecv <- &discordgo.Packet{SSRC: 7, Opus: opus}
	}
	require.Eventually(t, func() bool {
		for _, s := range sessions.ListSessions() {
			if len(s.Transcripts) == 1 && strings.Contains(s.Transcripts[0].Text, "Mock") {
				return true
			}
		}
		return false
	}, 5*time.Second, 50*time.Millisecond)
}

type secretTranscriber struct{ transcriber.MockTranscriber }

func (secretTranscriber) TranscribeWithContext([]byte, transcriber.TranscriptionOptions) (*transcriber.TranscriptResult, error) {
	return &transcriber.TranscriptResult{Text: "private words"}, nil
}

// MCP clients keep logs, so what people say must not end up there
func TestSpeechStaysOutOfTheLog(t *testing.T) {
	var log syncBuffer
	level := logrus.GetLevel()
	logrus.SetOutput(&log)
	logrus.SetLevel(logrus.DebugLevel)
	defer func() { logrus.SetOutput(os.Stderr); logrus.SetLevel(level) }()

	sessions := session.NewManager()
	id := sessions.CreateSession("g", "c")
	p := NewAsyncProcessor(&secretTranscriber{}, DefaultProcessorConfig())
	buffer := p.getOrCreateBuffer(7, "1", "alice", "alice", id, sessions, fixedResolver{})
	buffer.ProcessAudio(make([]byte, 4*48000*4), true)
	require.Eventually(t, func() bool { return len(sessions.TranscriptsSince(id, 0)) == 1 }, 5*time.Second, 20*time.Millisecond)
	p.Stop()
	require.Contains(t, log.String(), "Transcript")
	require.NotContains(t, log.String(), "private words")
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
