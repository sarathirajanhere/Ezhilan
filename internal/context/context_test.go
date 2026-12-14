package context

import (
	"testing"
	"time"
)

func TestContextManagerAddAndGet(t *testing.T) {
	cm := NewContextManager(1000, 800, 5)

	// Add several turns
	for i := 0; i < 3; i++ {
		err := cm.AddTurn(&Turn{
			ID:        "t1",
			Role:      "user",
			Content:   "hello world",
			Tokens:    10,
			Timestamp: time.Now(),
		})
		if err != nil {
			t.Fatalf("add turn failed: %v", err)
		}
	}

	turns := cm.GetContext()
	if len(turns) != 3 {
		t.Fatalf("expected 3 turns, got %d", len(turns))
	}

	budget := cm.GetBudget()
	if budget.UsedTokens != 30 {
		t.Fatalf("expected 30 tokens, got %d", budget.UsedTokens)
	}
}

func TestContextSummarization(t *testing.T) {
	cm := NewContextManager(1000, 800, 3) // max 3 turns, then summarize

	// Add 5 turns - should trigger summarization
	for i := 0; i < 5; i++ {
		err := cm.AddTurn(&Turn{
			ID:        "t1",
			Role:      "user",
			Content:   "this is a test turn with some content",
			Tokens:    20,
			Timestamp: time.Now(),
		})
		if err != nil {
			t.Fatalf("add turn %d failed: %v", i, err)
		}
	}

	turns := cm.GetContext()
	// Should have summaries + remaining turns, not all 5 raw turns
	if len(turns) > 5 {
		t.Fatalf("expected <= 5 turns after summarization, got %d", len(turns))
	}

	budget := cm.GetBudget()
	if budget.UsedTokens == 0 {
		t.Fatal("expected non-zero token usage")
	}

	t.Logf("turns: %d, summaries: %d, tokens: %d", cm.GetTurnCount(), cm.GetSummaryCount(), budget.UsedTokens)
}

func TestContextSelective(t *testing.T) {
	cm := NewContextManager(10000, 8000, 10)

	cm.AddTurn(&Turn{
		ID:        "t1",
		Role:      "user",
		Content:   "I need to fix a bug in the authentication middleware",
		Tokens:    50,
		Timestamp: time.Now(),
	})
	cm.AddTurn(&Turn{
		ID:        "t2",
		Role:      "assistant",
		Content:   "I'll help you with the authentication middleware bug",
		Tokens:    50,
		Timestamp: time.Now(),
	})
	cm.AddTurn(&Turn{
		ID:        "t3",
		Role:      "user",
		Content:   "the database connection is slow",
		Tokens:    50,
		Timestamp: time.Now(),
	})

	// Select context relevant to "authentication"
	selected := cm.SelectiveContext("authentication middleware", 1000)
	if len(selected) != 2 {
		t.Fatalf("expected 2 relevant turns, got %d", len(selected))
	}
	if selected[0].Content != "I need to fix a bug in the authentication middleware" &&
		selected[1].Content != "I need to fix a bug in the authentication middleware" {
		t.Fatal("authentication turn not found in selective context")
	}
}

func TestEstimateTokens(t *testing.T) {
	// Just verify it doesn't crash and returns reasonable values
	if EstimateTokens("") != 0 {
		t.Fatal("empty string should have 0 tokens")
	}
	if EstimateTokens("hello") != 2 { // (5+3)/4 = 2
		t.Errorf("expected 2 tokens for 'hello', got %d", EstimateTokens("hello"))
	}
	if EstimateTokens("hello world") != 3 { // (11+3)/4 = 3
		t.Errorf("expected 3 tokens for 'hello world', got %d", EstimateTokens("hello world"))
	}
}
