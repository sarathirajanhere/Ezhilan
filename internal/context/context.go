package context

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Budget represents token budget limits.
type Budget struct {
	MaxTokens    int `json:"max_tokens"`
	WarningLimit int `json:"warning_limit"` // warn when approaching this
	UsedTokens   int `json:"used_tokens"`
}

// ContextWindow manages a sliding window of conversation turns with summarization.
type ContextWindow struct {
	budget      *Budget
	turns       []*Turn
	summaries   []*Summary
	mu          sync.RWMutex
	maxTurns    int // max raw turns to keep before summarizing
}

// Turn represents a single conversation turn.
type Turn struct {
	ID        string    `json:"id"`
	Role      string    `json:"role"` // user, assistant, tool
	Content   string    `json:"content"`
	Tokens    int       `json:"tokens"`
	Timestamp time.Time `json:"timestamp"`
	ToolCalls []string  `json:"tool_calls,omitempty"`
}

// Summary represents a compressed summary of multiple turns.
type Summary struct {
	ID          string    `json:"id"`
	TurnRange   string    `json:"turn_range"` // e.g., "turns 1-10"
	Content     string    `json:"content"`    // compressed summary
	KeyDecisions []string  `json:"key_decisions"`
	CodeChanges []string  `json:"code_changes"` // files modified
	Tokens      int       `json:"tokens"`
	CreatedAt   time.Time `json:"created_at"`
}

// ContextManager manages the context window with budget enforcement.
type ContextManager struct {
	window  *ContextWindow
	budget  *Budget
	mu      sync.RWMutex
	onBudgetExceeded func() // callback when budget exceeded
}

// NewContextManager creates a new context manager.
func NewContextManager(maxTokens int, warningLimit int, maxTurns int) *ContextManager {
	return &ContextManager{
		window: &ContextWindow{
			budget: &Budget{
				MaxTokens:    maxTokens,
				WarningLimit: warningLimit,
			},
			turns:    []*Turn{},
			summaries: []*Summary{},
			maxTurns: maxTurns,
		},
		budget: &Budget{
			MaxTokens:    maxTokens,
			WarningLimit: warningLimit,
		},
	}
}

// AddTurn adds a new turn to the context window.
func (cm *ContextManager) AddTurn(turn *Turn) error {
	cm.mu.Lock()
	defer cm.mu.Unlock()

	cm.window.turns = append(cm.window.turns, turn)
	cm.budget.UsedTokens += turn.Tokens

	// Check if we need to summarize old turns
	if len(cm.window.turns) > cm.window.maxTurns {
		if err := cm.summarizeOldTurns(); err != nil {
			return err
		}
	}

	// Check budget
	if cm.budget.UsedTokens > cm.budget.MaxTokens {
		return fmt.Errorf("context budget exceeded: %d/%d tokens", cm.budget.UsedTokens, cm.budget.MaxTokens)
	}

	if cm.budget.UsedTokens > cm.budget.WarningLimit {
		// Warning - could trigger callback
	}

	return nil
}

// summarizeOldTurns summarizes the oldest turns into a single summary.
func (cm *ContextManager) summarizeOldTurns() error {
	// Keep the last maxTurns/2 turns, summarize the rest
	keepCount := cm.window.maxTurns / 2
	if keepCount < 1 {
		keepCount = 1
	}

	if len(cm.window.turns) <= keepCount {
		return nil
	}

	toSummarize := cm.window.turns[:len(cm.window.turns)-keepCount]
	kept := cm.window.turns[len(cm.window.turns)-keepCount:]

	// Build summary content
	var summaryContent strings.Builder
	var keyDecisions []string
	var codeChanges []string
	totalTokens := 0

	for _, t := range toSummarize {
		totalTokens += t.Tokens
		// Extract key info (simple heuristic)
		content := t.Content
		if len(content) > 200 {
			content = content[:200] + "..."
		}
		summaryContent.WriteString(fmt.Sprintf("%s: %s\n", t.Role, content))

		// Detect decisions
		if strings.Contains(strings.ToLower(t.Content), "decided") ||
			strings.Contains(strings.ToLower(t.Content), "will use") ||
			strings.Contains(strings.ToLower(t.Content), "going with") {
			keyDecisions = append(keyDecisions, content)
		}

		// Detect file changes
		re := regexp.MustCompile(`(?:wrote|edited|modified|created)\s+([^\s]+\.[a-z]+)`)
		matches := re.FindAllStringSubmatch(t.Content, -1)
		for _, m := range matches {
			if len(m) > 1 {
				codeChanges = append(codeChanges, m[1])
			}
		}
	}

	summary := &Summary{
		ID:           fmt.Sprintf("sum-%d", time.Now().UnixNano()),
		TurnRange:    fmt.Sprintf("turns 1-%d", len(toSummarize)),
		Content:      summaryContent.String(),
		KeyDecisions: keyDecisions,
		CodeChanges:  codeChanges,
		Tokens:       totalTokens,
		CreatedAt:    time.Now(),
	}

	cm.window.summaries = append(cm.window.summaries, summary)
	cm.window.turns = kept

	// Adjust budget: summaries cost fewer tokens than raw turns
	cm.budget.UsedTokens = totalTokens - summary.Tokens + summary.Tokens/4 // summaries cost 25% of original

	return nil
}

// GetContext returns the current context as a list of turns + summaries for the model.
func (cm *ContextManager) GetContext() []*Turn {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	var result []*Turn

	// Add summaries as system turns first
	for _, s := range cm.window.summaries {
		result = append(result, &Turn{
			ID:        s.ID,
			Role:      "system",
			Content:   fmt.Sprintf("[SUMMARY %s] %s\nKey decisions: %s\nCode changes: %s",
				s.TurnRange, s.Content, strings.Join(s.KeyDecisions, "; "), strings.Join(s.CodeChanges, "; ")),
			Tokens:    s.Tokens,
			Timestamp: s.CreatedAt,
		})
	}

	// Add raw turns
	result = append(result, cm.window.turns...)

	return result
}

// GetBudget returns the current budget status.
func (cm *ContextManager) GetBudget() *Budget {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	return &Budget{
		MaxTokens:    cm.budget.MaxTokens,
		WarningLimit: cm.budget.WarningLimit,
		UsedTokens:   cm.budget.UsedTokens,
	}
}

// GetTurnCount returns the number of raw turns.
func (cm *ContextManager) GetTurnCount() int {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return len(cm.window.turns)
}

// GetSummaryCount returns the number of summaries.
func (cm *ContextManager) GetSummaryCount() int {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return len(cm.window.summaries)
}

// EstimateTokens estimates token count for text (rough: 4 chars per token).
func EstimateTokens(text string) int {
	return (len(text) + 3) / 4
}

// OnBudgetExceeded sets a callback for when budget is exceeded.
func (cm *ContextManager) OnBudgetExceeded(callback func()) {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	cm.onBudgetExceeded = callback
}

// Clear clears all context.
func (cm *ContextManager) Clear() {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	cm.window.turns = []*Turn{}
	cm.window.summaries = []*Summary{}
	cm.budget.UsedTokens = 0
}

// SelectiveContext selects relevant context based on query keywords.
func (cm *ContextManager) SelectiveContext(query string, maxTokens int) []*Turn {
	cm.mu.RLock()
	defer cm.mu.RUnlock()

	queryLower := strings.ToLower(query)
	queryWords := strings.Fields(queryLower)

	// Score each turn by relevance
	type scoredTurn struct {
		turn  *Turn
		score int
	}

	var scored []scoredTurn
	for _, t := range cm.window.turns {
		score := 0
		contentLower := strings.ToLower(t.Content)
		for _, word := range queryWords {
			if strings.Contains(contentLower, word) {
				score++
			}
		}
		scored = append(scored, scoredTurn{turn: t, score: score})
	}

	// Sort by score (highest first)
	sort.Slice(scored, func(i, j int) bool {
		return scored[i].score > scored[j].score
	})

	// Select turns within token budget, only including relevant ones
	var result []*Turn
	usedTokens := 0
	for _, st := range scored {
		if st.score == 0 {
			continue // skip irrelevant turns
		}
		if usedTokens+st.turn.Tokens > maxTokens {
			break
		}
		result = append(result, st.turn)
		usedTokens += st.turn.Tokens
	}

	return result
}
