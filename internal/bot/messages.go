package bot

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/Mihonarium/discordgo"
	"github.com/sirupsen/logrus"
)

const (
	maxMessageLength = 1900
	// A message whose answer never came is offered once more after this time
	redeliverAfter = 5 * time.Minute
	maxDeliveries  = 2
	// Claude calls wait_for_speech in a loop, but may be busy with a task in between
	listenerGrace = 60 * time.Second
	// How long a message may wait when Claude was listening a moment ago
	unheardAfter = 90 * time.Second
)

const defaultUnheardText = "Claude is not listening right now. Ask Claude to follow the Discord call and it will get your message."

func unheardText() string {
	if text := os.Getenv("NOT_LISTENING_TEXT"); text != "" {
		return text
	}
	return defaultUnheardText
}

// Message is a Discord message that mentions the bot
type Message struct {
	ID        string
	ChannelID string
	UserID    string
	Username  string
	Text      string
	Time      time.Time

	delivered   time.Time
	deliveries  int
	answered    bool
	toldUnheard bool
}

// Inbox holds the messages that wait for an answer
type Inbox struct {
	mu       sync.Mutex
	messages []*Message
}

func (in *Inbox) add(m *Message) {
	in.mu.Lock()
	defer in.mu.Unlock()
	in.messages = append(in.messages, m)
	if len(in.messages) > 200 {
		in.messages = in.messages[len(in.messages)-200:]
	}
}

func (in *Inbox) take(now time.Time) []Message {
	in.mu.Lock()
	defer in.mu.Unlock()
	var out []Message
	for _, m := range in.messages {
		if m.answered || m.deliveries >= maxDeliveries || (m.deliveries > 0 && now.Sub(m.delivered) < redeliverAfter) {
			continue
		}
		m.delivered = now
		m.deliveries++
		out = append(out, *m)
	}
	return out
}

func (in *Inbox) find(id string) (Message, bool) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, m := range in.messages {
		if m.ID == id {
			return *m, true
		}
	}
	return Message{}, false
}

func (in *Inbox) markAnswered(id string) {
	in.mu.Lock()
	defer in.mu.Unlock()
	for _, m := range in.messages {
		if m.ID == id {
			m.answered = true
		}
	}
}

func (in *Inbox) unheard(now time.Time, listening bool) []Message {
	in.mu.Lock()
	defer in.mu.Unlock()
	var out []Message
	for _, m := range in.messages {
		if m.deliveries == 0 && !m.toldUnheard && (!listening || now.Sub(m.Time) > unheardAfter) {
			m.toldUnheard = true
			out = append(out, *m)
		}
	}
	return out
}

func (vb *VoiceBot) messageCreate(s *discordgo.Session, e *discordgo.MessageCreate) {
	if e.Author == nil || e.Author.Bot || s.State.User == nil {
		return
	}
	mentioned := false
	for _, u := range e.Mentions {
		mentioned = mentioned || u.ID == s.State.User.ID
	}
	if !mentioned {
		return
	}
	text := strings.NewReplacer("<@"+s.State.User.ID+">", "", "<@!"+s.State.User.ID+">", "").Replace(e.Content)
	name := e.Author.Username
	if e.Member != nil && e.Member.Nick != "" {
		name = e.Member.Nick
	}
	vb.inbox.add(&Message{
		ID: e.ID, ChannelID: e.ChannelID, UserID: e.Author.ID, Username: name,
		Text: strings.TrimSpace(text), Time: time.Now(),
	})
	if err := s.ChannelTyping(e.ChannelID); err != nil {
		logrus.WithError(err).Debug("Could not show typing")
	}
}

func (vb *VoiceBot) listening(now time.Time) bool {
	return now.Sub(time.Unix(0, vb.lastListen.Load())) < listenerGrace
}

func (vb *VoiceBot) owner() string {
	vb.mu.Lock()
	defer vb.mu.Unlock()
	return vb.followUserID
}

// TakeMessages returns the messages that still need an answer. Whoever calls
// this is listening.
func (vb *VoiceBot) TakeMessages() []Message {
	vb.lastListen.Store(time.Now().UnixNano())
	return vb.inbox.take(time.Now())
}

// Reply answers a message that mentioned the bot. Only such messages can be
// answered, so the bot never writes anywhere uninvited.
func (vb *VoiceBot) Reply(messageID, text string) error {
	m, ok := vb.inbox.find(messageID)
	if !ok {
		return fmt.Errorf("message %s did not mention the bot", messageID)
	}
	for _, part := range splitMessage(text) {
		if err := vb.send(m, part); err != nil {
			return fmt.Errorf("error sending reply: %w", err)
		}
	}
	vb.inbox.markAnswered(messageID)
	return nil
}

// Pending counts the speakers whose words still have to become text
func (vb *VoiceBot) Pending() int {
	if p, ok := vb.audioProcessor.(interface{ Pending() int }); ok {
		return p.Pending()
	}
	return 0
}

func (vb *VoiceBot) send(m Message, text string) error {
	_, err := vb.discord.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
		Content:   text,
		Reference: &discordgo.MessageReference{MessageID: m.ID, ChannelID: m.ChannelID},
		// Never ping everyone, whatever the text contains
		AllowedMentions: &discordgo.MessageAllowedMentions{RepliedUser: true},
	})
	return err
}

func (vb *VoiceBot) reportUnheard() {
	now := time.Now()
	for _, m := range vb.inbox.unheard(now, vb.listening(now)) {
		if vb.OnUnheard != nil && m.UserID == vb.owner() {
			vb.OnUnheard()
		}
		if err := vb.send(m, unheardText()); err != nil {
			logrus.WithError(err).Debug("Could not tell that nobody listens")
		}
	}
}

func splitMessage(text string) []string {
	var parts []string
	runes := []rune(strings.TrimSpace(text))
	for len(runes) > maxMessageLength {
		cut := maxMessageLength
		for i := cut; i > maxMessageLength/2; i-- {
			if runes[i] == '\n' || runes[i] == ' ' {
				cut = i
				break
			}
		}
		parts = append(parts, string(runes[:cut]))
		runes = []rune(strings.TrimSpace(string(runes[cut:])))
	}
	if len(runes) > 0 {
		parts = append(parts, string(runes))
	}
	return parts
}
