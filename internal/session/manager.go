package session

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
)

// Manager handles transcription sessions
type Manager struct {
	sessions map[string]*Session
	dir      string // Where transcripts are saved while they grow; empty means memory only
	mu       sync.RWMutex
}

// Session represents a transcription session
type Session struct {
	ID          string       `json:"id"`
	GuildID     string       `json:"guildId"`
	ChannelID   string       `json:"channelId"`
	StartTime   time.Time    `json:"startTime"`
	EndTime     *time.Time   `json:"endTime,omitempty"`
	Transcripts []Transcript `json:"transcripts"`
}

// Transcript represents a single transcribed message
type Transcript struct {
	Timestamp time.Time `json:"timestamp"`
	UserID    string    `json:"userId"`
	Username  string    `json:"username"`
	Text      string    `json:"text"`

	received time.Time // When the text became available
}

// Received returns when the text became available, which is later than when it was spoken
func (t Transcript) Received() time.Time {
	return t.received
}

// NewManager creates a new session manager
func NewManager() *Manager {
	return &Manager{
		sessions: make(map[string]*Session),
	}
}

// CreateSession creates a new transcription session
func (m *Manager) CreateSession(guildID, channelID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	session := &Session{
		ID:          uuid.New().String(),
		GuildID:     guildID,
		ChannelID:   channelID,
		StartTime:   time.Now(),
		Transcripts: []Transcript{},
	}

	m.sessions[session.ID] = session
	m.saveHeader(session)

	logrus.WithFields(logrus.Fields{
		"session_id": session.ID,
		"guild_id":   guildID,
		"channel_id": channelID,
	}).Debug("Session created")

	return session.ID
}

// AddTranscript adds a transcript to a session
func (m *Manager) AddTranscript(sessionID, userID, username, text string) error {
	return m.AddTranscriptAt(sessionID, userID, username, text, time.Now())
}

// AddTranscriptAt adds a transcript that was spoken at a given time
func (m *Manager) AddTranscriptAt(sessionID, userID, username, text string, spokenAt time.Time) error {
	logrus.WithFields(logrus.Fields{
		"session_id": sessionID,
		"user_id":    userID,
		"username":   username,
		"text_len":   len(text),
	}).Debug("AddTranscript called")

	m.mu.Lock()
	defer m.mu.Unlock()

	session, exists := m.sessions[sessionID]
	if !exists {
		logrus.WithFields(logrus.Fields{
			"session_id":              sessionID,
			"available_session_count": len(m.sessions),
		}).Error("Session not found for transcript")
		return fmt.Errorf("session %s not found", sessionID)
	}

	transcript := Transcript{
		Timestamp: spokenAt,
		UserID:    userID,
		Username:  username,
		Text:      text,
		received:  time.Now(),
	}

	session.Transcripts = append(session.Transcripts, transcript)
	m.saveTranscript(session, transcript)

	logrus.WithFields(logrus.Fields{
		"session_id":        sessionID,
		"user_id":           userID,
		"username":          username,
		"total_transcripts": len(session.Transcripts),
	}).Info("Transcript added to session successfully")

	logrus.WithFields(logrus.Fields{
		"session_id":        sessionID,
		"user_id":           userID,
		"username":          username,
		"text_length":       len(text),
		"total_transcripts": len(session.Transcripts),
	}).Debug("Transcript added to session")

	return nil
}

// EndSession marks a session as ended
func (m *Manager) EndSession(sessionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	session, exists := m.sessions[sessionID]
	if !exists {
		return fmt.Errorf("session %s not found", sessionID)
	}

	now := time.Now()
	session.EndTime = &now
	m.saveEnd(session)
	return nil
}

// GetSession retrieves a session by ID
func (m *Manager) GetSession(sessionID string) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	session, exists := m.sessions[sessionID]
	if !exists {
		return nil, fmt.Errorf("session %s not found", sessionID)
	}

	// A copy, because the call may still be growing
	snapshot := *session
	snapshot.Transcripts = append([]Transcript(nil), session.Transcripts...)
	return &snapshot, nil
}

// ListSessions returns all sessions, newest first
func (m *Manager) ListSessions() []Session {
	m.mu.RLock()
	defer m.mu.RUnlock()

	sessions := make([]Session, 0, len(m.sessions))
	for _, session := range m.sessions {
		sessions = append(sessions, *session)
	}
	sort.Slice(sessions, func(i, j int) bool { return sessions[i].StartTime.After(sessions[j].StartTime) })
	return sessions
}

// TranscriptsSince returns a copy of the transcripts of a session from index on
func (m *Manager) TranscriptsSince(sessionID string, index int) []Transcript {
	m.mu.RLock()
	defer m.mu.RUnlock()

	s := m.sessions[sessionID]
	if s == nil || index < 0 || index >= len(s.Transcripts) {
		return nil
	}
	return append([]Transcript(nil), s.Transcripts[index:]...)
}

// ExportSession exports a session to JSON file
func (m *Manager) ExportSession(sessionID string) (string, error) {
	session, err := m.GetSession(sessionID)
	if err != nil {
		return "", err
	}

	// Create exports directory
	exportDir := "exports"
	// #nosec G301 - Export directory needs to be readable for serving files
	if err := os.MkdirAll(exportDir, 0750); err != nil {
		return "", fmt.Errorf("error creating export directory: %w", err)
	}

	// Generate filename
	filename := fmt.Sprintf("session_%s_%s.json", session.ID, session.StartTime.Format("20060102_150405"))
	filepath := filepath.Join(exportDir, filename)

	// Marshal to JSON
	data, err := json.MarshalIndent(session, "", "  ")
	if err != nil {
		return "", fmt.Errorf("error marshaling session: %w", err)
	}

	// Write to file
	// #nosec G306 - Export files need to be readable by the user
	if err := os.WriteFile(filepath, data, 0640); err != nil {
		return "", fmt.Errorf("error writing file: %w", err)
	}

	return filepath, nil
}
