package messaging

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// MessageType defines the type of message.
type MessageType string

const (
	MessageTypeUpdate       MessageType = "update"
	MessageTypeBlocker      MessageType = "blocker"
	MessageTypeQuestion     MessageType = "question"
	MessageTypeApproval     MessageType = "approval"
	MessageTypeAnnouncement MessageType = "announcement"
	MessageTypeIntegration  MessageType = "integration"
)

// MessagePriority defines message priority.
type MessagePriority string

const (
	PriorityLow    MessagePriority = "low"
	PriorityMedium MessagePriority = "medium"
	PriorityHigh   MessagePriority = "high"
	PriorityUrgent MessagePriority = "urgent"
)

// Message represents a cross-agent message between team members.
type Message struct {
	ID               string            `json:"id"`
	ProjectID        string            `json:"project_id"`
	FromID           string            `json:"from_id"`         // ezhilan_id of sender
	FromName         string            `json:"from_name"`
	ToID             string            `json:"to_id,omitempty"`  // ezhilan_id of recipient (empty for broadcast)
	ToName           string            `json:"to_name,omitempty"`
	Type             MessageType       `json:"type"`
	Priority         MessagePriority   `json:"priority"`
	Content          string            `json:"content"`
	RelatedModule    string            `json:"related_module,omitempty"` // module_id if related to a specific module
	RelatedContract  string            `json:"related_contract,omitempty"` // contract_id if related to a contract
	ReadBy           []string          `json:"read_by"`          // ezhilan_ids that have read this
	CreatedAt        time.Time         `json:"created_at"`
	ReadAt           map[string]time.Time `json:"read_at,omitempty"` // ezhilan_id -> read timestamp
}

// ConversationThread represents a thread of related messages.
type ConversationThread struct {
	ID              string    `json:"id"`
	ProjectID       string    `json:"project_id"`
	Topic           string    `json:"topic"`
	ParticipantIDs  []string   `json:"participant_ids"` // ezhilan_ids
	MessageIDs      []string   `json:"message_ids"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

// Manager manages cross-agent messaging between team members.
type Manager struct {
	mu            sync.RWMutex
	messages      map[string]*Message       // message_id -> message
	threads       map[string]*ConversationThread // thread_id -> thread
	dir           string
	nextMessageID int
	nextThreadID  int
}

// NewManager creates a new messaging manager.
func NewManager(dir string) *Manager {
	return &Manager{
		messages:    make(map[string]*Message),
		threads:     make(map[string]*ConversationThread),
		dir:         dir,
	}
}

// Load loads messaging data from disk.
func (m *Manager) Load() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	messagesPath := filepath.Join(m.dir, "messages.json")
	threadsPath := filepath.Join(m.dir, "threads.json")

	if _, err := os.Stat(messagesPath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(messagesPath)
	if err != nil {
		return err
	}
	var messages []*Message
	if err := json.Unmarshal(data, &messages); err == nil {
		for _, msg := range messages {
			m.messages[msg.ID] = msg
			if msg.ID > fmt.Sprintf("msg-%d", m.nextMessageID) {
				var n int
				fmt.Sscanf(msg.ID, "msg-%d", &n)
				if n >= m.nextMessageID {
					m.nextMessageID = n + 1
				}
			}
		}
	}

	if _, err := os.Stat(threadsPath); os.IsNotExist(err) {
		return nil
	}

	data, err = os.ReadFile(threadsPath)
	if err != nil {
		return err
	}
	var threads []*ConversationThread
	if err := json.Unmarshal(data, &threads); err == nil {
		for _, t := range threads {
			m.threads[t.ID] = t
			if t.ID > fmt.Sprintf("thread-%d", m.nextThreadID) {
				var n int
				fmt.Sscanf(t.ID, "thread-%d", &n)
				if n >= m.nextThreadID {
					m.nextThreadID = n + 1
				}
			}
		}
	}

	return nil
}

// Save persists messaging data to disk.
func (m *Manager) Save() error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return err
	}

	msgs := make([]*Message, 0, len(m.messages))
	for _, msg := range m.messages {
		msgs = append(msgs, msg)
	}
	data, err := json.MarshalIndent(msgs, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(m.dir, "messages.json"), data, 0o644); err != nil {
		return err
	}

	threads := make([]*ConversationThread, 0, len(m.threads))
	for _, t := range m.threads {
		threads = append(threads, t)
	}
	data, err = json.MarshalIndent(threads, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(m.dir, "threads.json"), data, 0o644)
}

// SendMessage sends a message from one Ezhilan to another (or broadcast).
func (m *Manager) SendMessage(projectID, fromID, fromName, toID, toName string, msgType MessageType, priority MessagePriority, content string, relatedModule, relatedContract string) (*Message, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.nextMessageID++
	msgID := fmt.Sprintf("msg-%d", m.nextMessageID)

	msg := &Message{
		ID:               msgID,
		ProjectID:        projectID,
		FromID:           fromID,
		FromName:         fromName,
		ToID:             toID,
		ToName:           toName,
		Type:             msgType,
		Priority:         priority,
		Content:          content,
		RelatedModule:    relatedModule,
		RelatedContract:  relatedContract,
		ReadBy:           []string{fromID}, // sender has read it
		ReadAt:           map[string]time.Time{fromID: time.Now()},
		CreatedAt:        time.Now(),
	}
	m.messages[msgID] = msg

	// Add to thread if related module or contract
	if relatedModule != "" || relatedContract != "" {
		threadID := fmt.Sprintf("thread-%s-%s", relatedModule, relatedContract)
		thread, exists := m.threads[threadID]
		if !exists {
			m.nextThreadID++
			thread = &ConversationThread{
				ID:            threadID,
				ProjectID:     projectID,
				Topic:         fmt.Sprintf("Module %s / Contract %s", relatedModule, relatedContract),
				ParticipantIDs: []string{fromID},
				MessageIDs:    []string{msgID},
				CreatedAt:     time.Now(),
				UpdatedAt:     time.Now(),
			}
			m.threads[threadID] = thread
		} else {
			// Add participant if new
			found := false
			for _, pid := range thread.ParticipantIDs {
				if pid == fromID {
					found = true
					break
				}
			}
			if !found {
				thread.ParticipantIDs = append(thread.ParticipantIDs, fromID)
			}
			thread.MessageIDs = append(thread.MessageIDs, msgID)
			thread.UpdatedAt = time.Now()
		}
	}

	return msg, nil
}

// GetMessage returns a message by ID.
func (m *Manager) GetMessage(messageID string) (*Message, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	msg, ok := m.messages[messageID]
	return msg, ok
}

// GetAllMessages returns all messages for a project, newest first.
func (m *Manager) GetAllMessages(projectID string) []*Message {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*Message
	for _, msg := range m.messages {
		if msg.ProjectID == projectID {
			result = append(result, msg)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

// GetMessagesForAgent returns messages sent to or from a specific Ezhilan.
func (m *Manager) GetMessagesForAgent(ezhilanID string) []*Message {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*Message
	for _, msg := range m.messages {
		if msg.FromID == ezhilanID || msg.ToID == ezhilanID || msg.ToID == "" {
			result = append(result, msg)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

// GetUnreadMessages returns unread messages for a specific Ezhilan.
func (m *Manager) GetUnreadMessages(ezhilanID string) []*Message {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*Message
	for _, msg := range m.messages {
		// Message is unread for this ezhilan if:
		// - It's a broadcast (ToID == "") and ezhilan hasn't read it
		// - It's addressed to this ezhilan and they haven't read it
		if msg.ToID != "" && msg.ToID != ezhilanID {
			continue
		}
		if _, read := msg.ReadAt[ezhilanID]; read {
			continue
		}
		result = append(result, msg)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

// MarkMessageRead marks a message as read by an Ezhilan.
func (m *Manager) MarkMessageRead(messageID, ezhilanID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	msg, ok := m.messages[messageID]
	if !ok {
		return fmt.Errorf("message %s not found", messageID)
	}

	// Check if already read
	for _, id := range msg.ReadBy {
		if id == ezhilanID {
			return nil // already read
		}
	}

	msg.ReadBy = append(msg.ReadBy, ezhilanID)
	if msg.ReadAt == nil {
		msg.ReadAt = make(map[string]time.Time)
	}
	msg.ReadAt[ezhilanID] = time.Now()

	return nil
}

// GetThread returns a conversation thread by ID.
func (m *Manager) GetThread(threadID string) (*ConversationThread, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	thread, ok := m.threads[threadID]
	return thread, ok
}

// GetThreadsForProject returns all threads for a project.
func (m *Manager) GetThreadsForProject(projectID string) []*ConversationThread {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*ConversationThread
	for _, t := range m.threads {
		if t.ProjectID == projectID {
			result = append(result, t)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].UpdatedAt.After(result[j].UpdatedAt)
	})
	return result
}

// GetThreadMessages returns all messages in a thread.
func (m *Manager) GetThreadMessages(threadID string) []*Message {
	m.mu.RLock()
	defer m.mu.RUnlock()

	thread, ok := m.threads[threadID]
	if !ok {
		return nil
	}

	var result []*Message
	for _, msgID := range thread.MessageIDs {
		if msg, ok := m.messages[msgID]; ok {
			result = append(result, msg)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.Before(result[j].CreatedAt)
	})
	return result
}

// Stats returns messaging statistics.
type Stats struct {
	MessageCount   int `json:"message_count"`
	ThreadCount    int `json:"thread_count"`
	UnreadCount    int `json:"unread_count"`
}

// Stats returns messaging statistics.
func (m *Manager) Stats() Stats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	stats := Stats{MessageCount: len(m.messages), ThreadCount: len(m.threads)}

	// Count unread across all messages (approximate - counts messages with any unread recipients)
	for _, msg := range m.messages {
		if len(msg.ReadBy) == 0 {
			stats.UnreadCount++
		}
	}
	return stats
}
