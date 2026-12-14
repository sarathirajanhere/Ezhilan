package negotiation

import (
	"fmt"
	"sync"
	"time"
)

// MessageType represents the type of negotiation message.
type MessageType string

const (
	MessageTypeProposal   MessageType = "proposal"
	MessageTypeChallenge  MessageType = "challenge"
	MessageTypeCounter    MessageType = "counter"
	MessageTypeAgreement  MessageType = "agreement"
	MessageTypeDisagreement MessageType = "disagreement"
	MessageTypeEscalation MessageType = "escalation"
)

// NegotiationMessage represents a message in the negotiation protocol.
type NegotiationMessage struct {
	ID        string         `json:"id"`
	Type      MessageType    `json:"type"`
	From      string         `json:"from"` // agent ID
	To        string         `json:"to"`   // agent ID or "all"
	Topic     string         `json:"topic"`
	Content   string         `json:"content"`
	Evidence  []string       `json:"evidence"` // supporting evidence
	Timestamp time.Time      `json:"timestamp"`
	Resolved  bool           `json:"resolved"`
}

// NegotiationSession represents a negotiation between agents.
type NegotiationSession struct {
	ID        string             `json:"id"`
	Topic     string             `json:"topic"`
	Messages  []NegotiationMessage `json:"messages"`
	Participants []string        `json:"participants"`
	Status    SessionStatus      `json:"status"`
	CreatedAt time.Time          `json:"created_at"`
	ResolvedAt *time.Time        `json:"resolved_at,omitempty"`
	Resolution string            `json:"resolution,omitempty"`
}

// SessionStatus represents the status of a negotiation session.
type SessionStatus string

const (
	SessionStatusOpen     SessionStatus = "open"
	SessionStatusResolved SessionStatus = "resolved"
	SessionStatusEscalated SessionStatus = "escalated"
	SessionStatusStale    SessionStatus = "stale"
)

// NegotiationEngine manages agent negotiations.
type NegotiationEngine struct {
	sessions map[string]*NegotiationSession
	mu       sync.RWMutex
}

// NewNegotiationEngine creates a new negotiation engine.
func NewNegotiationEngine() *NegotiationEngine {
	return &NegotiationEngine{
		sessions: make(map[string]*NegotiationSession),
	}
}

// CreateSession creates a new negotiation session.
func (n *NegotiationEngine) CreateSession(id, topic string, participants []string) *NegotiationSession {
	n.mu.Lock()
	defer n.mu.Unlock()

	session := &NegotiationSession{
		ID:            id,
		Topic:         topic,
		Participants:  participants,
		Status:        SessionStatusOpen,
		CreatedAt:     time.Now(),
		Messages:      []NegotiationMessage{},
	}
	n.sessions[id] = session
	return session
}

// PostMessage posts a message to a negotiation session.
func (n *NegotiationEngine) PostMessage(sessionID string, msg NegotiationMessage) error {
	n.mu.Lock()
	defer n.mu.Unlock()

	session, exists := n.sessions[sessionID]
	if !exists {
		return fmt.Errorf("session %s not found", sessionID)
	}

	msg.ID = fmt.Sprintf("msg-%d", time.Now().UnixNano())
	msg.Timestamp = time.Now()
	session.Messages = append(session.Messages, msg)

	// Auto-resolve if agreement
	if msg.Type == MessageTypeAgreement {
		session.Status = SessionStatusResolved
		session.Resolution = msg.Content
		now := time.Now()
		session.ResolvedAt = &now
	}

	return nil
}

// GetSession returns a negotiation session by ID.
func (n *NegotiationEngine) GetSession(id string) (*NegotiationSession, error) {
	n.mu.RLock()
	defer n.mu.RUnlock()

	session, exists := n.sessions[id]
	if !exists {
		return nil, fmt.Errorf("session %s not found", id)
	}
	return session, nil
}

// GetOpenSessions returns all open negotiation sessions.
func (n *NegotiationEngine) GetOpenSessions() []*NegotiationSession {
	n.mu.RLock()
	defer n.mu.RUnlock()

	var sessions []*NegotiationSession
	for _, session := range n.sessions {
		if session.Status == SessionStatusOpen {
			sessions = append(sessions, session)
		}
	}
	return sessions
}

// EscalateSession escalates a session to a higher authority.
func (n *NegotiationEngine) EscalateSession(id string, reason string) error {
	n.mu.Lock()
	defer n.mu.Unlock()

	session, exists := n.sessions[id]
	if !exists {
		return fmt.Errorf("session %s not found", id)
	}

	session.Status = SessionStatusEscalated
	msg := NegotiationMessage{
		ID:        fmt.Sprintf("msg-%d", time.Now().UnixNano()),
		Type:      MessageTypeEscalation,
		From:      "system",
		To:        "all",
		Topic:     session.Topic,
		Content:   reason,
		Timestamp: time.Now(),
	}
	session.Messages = append(session.Messages, msg)
	return nil
}

// GetSessionHistory returns all messages in a session.
func (n *NegotiationEngine) GetSessionHistory(id string) ([]NegotiationMessage, error) {
	n.mu.RLock()
	defer n.mu.RUnlock()

	session, exists := n.sessions[id]
	if !exists {
		return nil, fmt.Errorf("session %s not found", id)
	}
	return session.Messages, nil
}
