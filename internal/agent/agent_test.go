package agent

import (
	"strings"
	"testing"
	"time"
)

func TestSpawnAndList(t *testing.T) {
	m := NewManager()

	a, err := m.Spawn(Config{Name: "researcher", ParentID: "sess-1", MaxTokens: 10000})
	if err != nil {
		t.Fatalf("spawn failed: %v", err)
	}
	if a.ID == "" {
		t.Fatal("expected non-empty id")
	}
	if a.Name != "researcher" {
		t.Fatalf("expected name researcher, got %s", a.Name)
	}
	if a.Status != StatusIdle {
		t.Fatalf("expected idle, got %s", a.Status)
	}
	if a.MaxTokens != 10000 {
		t.Fatalf("expected max 10000, got %d", a.MaxTokens)
	}

	ag := m.List()
	if len(ag) != 1 {
		t.Fatalf("expected 1 agent, got %d", len(ag))
	}
	if ag[0].ID != a.ID {
		t.Fatal("list returned wrong agent")
	}

	t.Log("PASS: spawn and list work")
}

func TestDefaultMaxTokens(t *testing.T) {
	m := NewManager()
	a, err := m.Spawn(Config{Name: "default", ParentID: "s"})
	if err != nil {
		t.Fatalf("spawn failed: %v", err)
	}
	if a.MaxTokens != 30000 {
		t.Fatalf("expected default 30000, got %d", a.MaxTokens)
	}
	t.Log("PASS: default max tokens is 30000")
}

func TestAddMessageAndBudget(t *testing.T) {
	m := NewManager()
	a, _ := m.Spawn(Config{Name: "budget-test", ParentID: "s", MaxTokens: 100})

	// Add a message that exceeds the budget
	err := m.AddMessage(a.ID, "user", strings.Repeat("x", 500)) // ~125 tokens
	if err == nil {
		t.Fatal("expected budget exceeded error")
	}
	if !strings.Contains(err.Error(), "budget exceeded") {
		t.Fatalf("unexpected error: %v", err)
	}
	if a.Status != StatusBlocked {
		t.Fatalf("expected blocked, got %s", a.Status)
	}

	t.Log("PASS: token budget enforcement works")
}

func TestCheckpoint(t *testing.T) {
	m := NewManager()
	a, _ := m.Spawn(Config{Name: "ckpt", ParentID: "s"})

	err := m.SetCheckpoint(a.ID, "almost done, need to verify tests")
	if err != nil {
		t.Fatalf("set checkpoint failed: %v", err)
	}

	a2 := m.Get(a.ID)
	if a2.Checkpoint != "almost done, need to verify tests" {
		t.Fatalf("checkpoint not saved: %q", a2.Checkpoint)
	}

	t.Log("PASS: checkpoint works")
}

func TestIncrementToolCalls(t *testing.T) {
	m := NewManager()
	a, _ := m.Spawn(Config{Name: "tools", ParentID: "s"})

	if err := m.IncrementToolCalls(a.ID); err != nil {
		t.Fatalf("increment failed: %v", err)
	}
	if err := m.IncrementToolCalls(a.ID); err != nil {
		t.Fatalf("increment failed: %v", err)
	}

	a2 := m.Get(a.ID)
	if a2.ToolCalls != 2 {
		t.Fatalf("expected 2 tool calls, got %d", a2.ToolCalls)
	}

	t.Log("PASS: tool call counting works")
}

func TestTerminate(t *testing.T) {
	m := NewManager()
	a, _ := m.Spawn(Config{Name: "killme", ParentID: "s"})

	if err := m.Terminate(a.ID); err != nil {
		t.Fatalf("terminate failed: %v", err)
	}

	if m.Get(a.ID) != nil {
		t.Fatal("agent should be removed after terminate")
	}

	if err := m.Terminate("nonexistent"); err == nil {
		t.Fatal("expected error for nonexistent agent")
	}

	t.Log("PASS: terminate works")
}

func TestContextSnapshot(t *testing.T) {
	m := NewManager()
	a, _ := m.Spawn(Config{Name: "snapshot", ParentID: "s"})

	m.AddMessage(a.ID, "user", "hello")
	m.AddMessage(a.ID, "assistant", "hi there")

	snap, err := m.ContextSnapshot(a.ID)
	if err != nil {
		t.Fatalf("snapshot failed: %v", err)
	}
	if len(snap) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(snap))
	}
	if snap[0].Content != "hello" || snap[1].Content != "hi there" {
		t.Fatal("snapshot content mismatch")
	}

	_, err = m.ContextSnapshot("nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent agent")
	}

	t.Log("PASS: context snapshot works")
}

var _ = time.Second
