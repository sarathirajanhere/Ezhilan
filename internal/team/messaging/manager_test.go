package messaging

import (
	"testing"
	"time"
)

func TestManagerSendMessage(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	msg, err := m.SendMessage("proj-1", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeUpdate, PriorityMedium, "Started work on auth module", "mod-1", "")
	if err != nil {
		t.Fatalf("send message: %v", err)
	}
	if msg.ID == "" {
		t.Error("expected message ID to be assigned")
	}
	if msg.FromID != "ezh-1" {
		t.Errorf("expected from_id ezh-1, got %s", msg.FromID)
	}
	if msg.ToID != "ezh-2" {
		t.Errorf("expected to_id ezh-2, got %s", msg.ToID)
	}
	if msg.Type != MessageTypeUpdate {
		t.Errorf("expected type update, got %s", msg.Type)
	}
	if len(msg.ReadBy) != 1 || msg.ReadBy[0] != "ezh-1" {
		t.Errorf("expected sender in read_by, got %v", msg.ReadBy)
	}
}

func TestManagerSendBroadcast(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	msg, err := m.SendMessage("proj-1", "ezh-1", "Alice", "", "", MessageTypeAnnouncement, PriorityHigh, "Team meeting at 3pm", "", "")
	if err != nil {
		t.Fatalf("send broadcast: %v", err)
	}
	if msg.ToID != "" {
		t.Error("expected empty to_id for broadcast")
	}
}

func TestManagerGetMessage(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	msg, _ := m.SendMessage("proj-1", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeQuestion, PriorityMedium, "Question about API", "", "")

	found, ok := m.GetMessage(msg.ID)
	if !ok {
		t.Fatal("expected to find message")
	}
	if found.ID != msg.ID {
		t.Errorf("expected message %s, got %s", msg.ID, found.ID)
	}
}

func TestManagerGetAllMessages(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.SendMessage("proj-1", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeUpdate, PriorityLow, "First message", "", "")
	m.SendMessage("proj-1", "ezh-2", "Bob", "ezh-1", "Alice", MessageTypeUpdate, PriorityLow, "Second message", "", "")
	m.SendMessage("proj-2", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeUpdate, PriorityLow, "Other project message", "", "")

	messages := m.GetAllMessages("proj-1")
	if len(messages) != 2 {
		t.Errorf("expected 2 messages for proj-1, got %d", len(messages))
	}
	if messages[0].Content != "Second message" {
		t.Errorf("expected newest first, got %s", messages[0].Content)
	}
}

func TestManagerGetMessagesForAgent(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.SendMessage("proj-1", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeUpdate, PriorityLow, "Direct to Bob", "", "")
	m.SendMessage("proj-1", "ezh-2", "Bob", "ezh-1", "Alice", MessageType("reply"), PriorityLow, "Reply to Alice", "", "")
	m.SendMessage("proj-1", "ezh-1", "Alice", "", "", MessageTypeAnnouncement, PriorityLow, "Broadcast", "", "")

	aliceMessages := m.GetMessagesForAgent("ezh-1")
	if len(aliceMessages) != 3 {
		t.Errorf("expected 3 messages for ezh-1 (sent + received + broadcast), got %d", len(aliceMessages))
	}

	bobMessages := m.GetMessagesForAgent("ezh-2")
	if len(bobMessages) != 3 {
		t.Errorf("expected 3 messages for ezh-2 (received + sent + broadcast), got %d", len(bobMessages))
	}
}

func TestManagerGetUnreadMessages(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.SendMessage("proj-1", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeUpdate, PriorityLow, "Unread message", "", "")
	m.SendMessage("proj-1", "ezh-2", "Bob", "ezh-1", "Alice", MessageTypeUpdate, PriorityLow, "Another unread", "", "")

	unread := m.GetUnreadMessages("ezh-2")
	if len(unread) != 1 {
		t.Errorf("expected 1 unread for ezh-2, got %d", len(unread))
	}
	if unread[0].Content != "Unread message" {
		t.Errorf("expected unread message content, got %s", unread[0].Content)
	}

	// Mark as read
	if err := m.MarkMessageRead(unread[0].ID, "ezh-2"); err != nil {
		t.Fatalf("mark read: %v", err)
	}

	unread = m.GetUnreadMessages("ezh-2")
	if len(unread) != 0 {
		t.Errorf("expected 0 unread after marking read, got %d", len(unread))
	}
}

func TestManagerMarkMessageRead(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	msg, _ := m.SendMessage("proj-1", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeUpdate, PriorityLow, "Test", "", "")

	if err := m.MarkMessageRead(msg.ID, "ezh-2"); err != nil {
		t.Fatalf("mark read: %v", err)
	}

	found, ok := m.GetMessage(msg.ID)
	if !ok {
		t.Fatal("expected to find message")
	}
	if _, read := found.ReadAt["ezh-2"]; !read {
		t.Error("expected ezh-2 in read_at")
	}

	// Marking again should not error
	if err := m.MarkMessageRead(msg.ID, "ezh-2"); err != nil {
		t.Errorf("expected no error for duplicate read: %v", err)
	}
}

func TestManagerMarkMessageReadNotFound(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	if err := m.MarkMessageRead("nonexistent", "ezh-1"); err == nil {
		t.Error("expected error for nonexistent message")
	}
}

func TestManagerThreadCreation(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.SendMessage("proj-1", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeUpdate, PriorityLow, "Message about mod-1", "mod-1", "")

	thread, ok := m.GetThread("thread-mod-1-")
	if !ok {
		t.Fatal("expected to find thread")
	}
	if len(thread.MessageIDs) != 1 {
		t.Errorf("expected 1 message in thread, got %d", len(thread.MessageIDs))
	}
	if len(thread.ParticipantIDs) != 1 {
		t.Errorf("expected 1 participant, got %d", len(thread.ParticipantIDs))
	}
}

func TestManagerGetThreadsForProject(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.SendMessage("proj-1", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeUpdate, PriorityLow, "About mod-1", "mod-1", "")
	m.SendMessage("proj-1", "ezh-2", "Bob", "ezh-1", "Alice", MessageTypeUpdate, PriorityLow, "About mod-2", "mod-2", "")
	m.SendMessage("proj-2", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeUpdate, PriorityLow, "Other project", "mod-3", "")

	threads := m.GetThreadsForProject("proj-1")
	if len(threads) != 2 {
		t.Errorf("expected 2 threads for proj-1, got %d", len(threads))
	}
}

func TestManagerGetThreadMessages(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.SendMessage("proj-1", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeUpdate, PriorityLow, "First", "mod-1", "")
	m.SendMessage("proj-1", "ezh-2", "Bob", "ezh-1", "Alice", MessageTypeUpdate, PriorityLow, "Second", "mod-1", "")

	messages := m.GetThreadMessages("thread-mod-1-")
	if len(messages) != 2 {
		t.Errorf("expected 2 messages in thread, got %d", len(messages))
	}
	if messages[0].Content != "First" {
		t.Errorf("expected first message to be 'First', got %s", messages[0].Content)
	}
}

func TestManagerStats(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.SendMessage("proj-1", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeUpdate, PriorityLow, "Test", "", "")

	stats := m.Stats()
	if stats.MessageCount != 1 {
		t.Errorf("expected 1 message, got %d", stats.MessageCount)
	}
	if stats.ThreadCount != 0 {
		t.Errorf("expected 0 threads (no related module/contract), got %d", stats.ThreadCount)
	}
}

func TestManagerSaveLoad(t *testing.T) {
	dir := t.TempDir()
	m1 := NewManager(dir)

	msg, _ := m1.SendMessage("proj-1", "ezh-1", "Alice", "ezh-2", "Bob", MessageTypeBlocker, PriorityHigh, "Blocked on API", "mod-1", "")

	if err := m1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	m2 := NewManager(dir)
	if err := m2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	found, ok := m2.GetMessage(msg.ID)
	if !ok {
		t.Fatal("expected message to persist after load")
	}
	if found.Content != "Blocked on API" {
		t.Errorf("expected content 'Blocked on API', got %s", found.Content)
	}
	if found.Priority != PriorityHigh {
		t.Errorf("expected priority high, got %s", found.Priority)
	}
}

var _ = time.Second
