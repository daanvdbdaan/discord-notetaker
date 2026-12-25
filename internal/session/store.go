package session

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/sirupsen/logrus"
)

// A short absence, a lost connection or a restart continues the same call
const resumeWindow = 10 * time.Minute

type record struct {
	Header  *Session    `json:"session,omitempty"`
	Line    *Transcript `json:"line,omitempty"`
	EndTime *time.Time  `json:"endTime,omitempty"`
}

// NewStoredManager creates a manager that writes every line to dir at once, so
// a crash or restart during a long call loses nothing that was transcribed.
func NewStoredManager(dir string) (*Manager, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("error creating transcript directory: %w", err)
	}
	m := NewManager()
	m.dir = dir

	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		return nil, err
	}
	for _, file := range files {
		s, err := load(file)
		if err != nil || s == nil {
			logrus.WithError(err).WithField("file", file).Warn("Skipping unreadable transcript")
			continue
		}
		m.sessions[s.ID] = s
	}
	return m, nil
}

func load(file string) (*Session, error) {
	f, err := os.Open(file) // #nosec G304 -- our own transcript directory
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var s *Session
	var last time.Time
	scanner := bufio.NewScanner(f)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var r record
		if json.Unmarshal(scanner.Bytes(), &r) != nil {
			continue // A line cut off by a crash
		}
		switch {
		case r.Header != nil:
			s = r.Header
			s.Transcripts = []Transcript{}
			last = s.StartTime
		case s == nil:
		case r.Line != nil:
			s.Transcripts = append(s.Transcripts, *r.Line)
			if r.Line.Timestamp.After(last) {
				last = r.Line.Timestamp
			}
		case r.EndTime != nil:
			last = *r.EndTime
		}
	}
	if s != nil {
		s.EndTime = &last
	}
	return s, scanner.Err()
}

func (m *Manager) path(s *Session, ext string) string {
	return filepath.Join(m.dir, fmt.Sprintf("%s_%.8s%s", s.StartTime.Format("2006-01-02_1504"), s.ID, ext))
}

func (m *Manager) write(s *Session, r record, text string) {
	if m.dir == "" {
		return
	}
	data, err := json.Marshal(r)
	if err == nil {
		err = appendFile(m.path(s, ".jsonl"), append(data, '\n'))
	}
	if err == nil {
		err = appendFile(m.path(s, ".txt"), []byte(text+"\r\n"))
	}
	if err != nil {
		logrus.WithError(err).Error("Could not save transcript to disk")
	}
}

func appendFile(name string, data []byte) error {
	f, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) // #nosec G304
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func (m *Manager) saveHeader(s *Session) {
	m.write(s, record{Header: &Session{ID: s.ID, GuildID: s.GuildID, ChannelID: s.ChannelID, StartTime: s.StartTime}},
		"Gesprek van "+s.StartTime.Format("02/01/2006 15:04"))
}

func (m *Manager) saveTranscript(s *Session, t Transcript) {
	m.write(s, record{Line: &t}, fmt.Sprintf("[%s] %s: %s", t.Timestamp.Format("15:04:05"), t.Username, t.Text))
}

func (m *Manager) saveEnd(s *Session) {
	m.write(s, record{EndTime: s.EndTime}, "Einde "+s.EndTime.Format("15:04:05"))
}

// StartSession continues the last call in this channel when it stopped only
// moments ago, and otherwise creates a new session.
func (m *Manager) StartSession(guildID, channelID string) (id string, resumed bool) {
	m.mu.Lock()
	last := m.latestLocked()
	if last != nil && last.GuildID == guildID && last.ChannelID == channelID &&
		(last.EndTime == nil || time.Since(*last.EndTime) < resumeWindow) {
		last.EndTime = nil
		m.mu.Unlock()
		return last.ID, true
	}
	m.mu.Unlock()
	return m.CreateSession(guildID, channelID), false
}

func (m *Manager) latestLocked() *Session {
	var latest *Session
	for _, s := range m.sessions {
		if latest == nil || s.StartTime.After(latest.StartTime) {
			latest = s
		}
	}
	return latest
}

// Latest describes the most recently started session
func (m *Manager) Latest() (id string, lines int, endTime *time.Time) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	s := m.latestLocked()
	if s == nil {
		return "", 0, nil
	}
	if s.EndTime != nil {
		t := *s.EndTime
		endTime = &t
	}
	return s.ID, len(s.Transcripts), endTime
}
