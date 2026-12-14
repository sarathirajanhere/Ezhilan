package session

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Turn records a single model turn: prompt, response, and tool calls made.
type Turn struct {
	ID        string             `json:"id"`
	Timestamp time.Time          `json:"timestamp"`
	Prompt    string             `json:"prompt"`
	Response  string             `json:"response"`
	ToolCalls []ToolCallRecord   `json:"tool_calls"`
}

// ToolCallRecord logs one tool invocation and its result.
type ToolCallRecord struct {
	Name    string `json:"name"`
	Args    string `json:"args"`
	Result  string `json:"result"`
	Error   string `json:"error,omitempty"`
}

// Session is a durable conversation: every turn and tool call is appended
// as it happens, so closing the window never loses work.
type Session struct {
	ID         string    `json:"id"`
	WorkingDir string    `json:"working_dir"`
	Transcript []Turn    `json:"transcript"`
	savedCount int       // number of turns already persisted to disk
}

// New creates a session for the given working directory.
func New(id, workingDir string) *Session {
	return &Session{
		ID:         id,
		WorkingDir: workingDir,
		Transcript: []Turn{},
	}
}

// Append adds a turn to the transcript.
func (s *Session) Append(t Turn) {
	s.Transcript = append(s.Transcript, t)
}

// Save appends only new (not-yet-saved) turns as JSONL under
// .ezhilan/sessions/<id>.jsonl. Crash-safe: each turn is written as its own
// line, so a partial write never corrupts earlier turns.
func (s *Session) Save(ezhDir string) error {
	if s.savedCount >= len(s.Transcript) {
		return nil // nothing new to persist
	}

	sessDir := filepath.Join(ezhDir, "sessions")
	if err := os.MkdirAll(sessDir, 0o755); err != nil {
		return err
	}

	path := filepath.Join(sessDir, s.ID+".jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	for i := s.savedCount; i < len(s.Transcript); i++ {
		t := s.Transcript[i]
		b, err := json.Marshal(t)
		if err != nil {
			return err
		}
		if _, err := f.Write(append(b, '\n')); err != nil {
			return err
		}
	}
	s.savedCount = len(s.Transcript)
	return nil
}

// Load reads a session transcript from .ezhilan/sessions/<id>.jsonl.
func Load(id, ezhDir string) (*Session, error) {
	path := filepath.Join(ezhDir, "sessions", id+".jsonl")
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	s := &Session{ID: id}
	dec := json.NewDecoder(f)
	for dec.More() {
		var t Turn
		if err := dec.Decode(&t); err != nil {
			return nil, err
		}
		s.Append(t)
	}
	s.savedCount = len(s.Transcript)
	return s, nil
}

// newID generates a random session id.
func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "session"
	}
	return hex.EncodeToString(b)
}

// NewRandom creates a session with a random id for the given working directory.
func NewRandom(workingDir string) *Session {
	return &Session{
		ID:         newID(),
		WorkingDir: workingDir,
		Transcript: []Turn{},
	}
}

var _ = time.Now
