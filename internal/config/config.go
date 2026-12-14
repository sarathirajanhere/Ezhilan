package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// ApprovalPolicy defines when the harness should ask for user approval.
type ApprovalPolicy string

const (
	// ApprovalAuto approves all tool calls automatically.
	ApprovalAuto ApprovalPolicy = "auto"
	// ApprovalRead approves read-only calls, prompts on write/dangerous.
	ApprovalRead ApprovalPolicy = "read"
	// ApprovalAll prompts for every tool call.
	ApprovalAll ApprovalPolicy = "all"
)

// Config is the Ezhilan harness configuration.
type Config struct {
	Provider     string         `yaml:"provider"`      // openai, anthropic
	Model        string         `yaml:"model"`         // default model name
	BaseURL      string         `yaml:"base_url"`      // custom API base URL (OpenRouter, Ollama, etc.)
	Temperature  float64        `yaml:"temperature"`   // model temperature
	MaxTokens    int            `yaml:"max_tokens"`    // max output tokens
	Approval     ApprovalPolicy `yaml:"approval"`      // auto, read, all
	CostBudget   float64        `yaml:"cost_budget"`   // max cost in USD before stopping
	ContextBudget int           `yaml:"context_budget"` // per-agent context token budget
}

// DefaultConfig returns a sensible default configuration.
func DefaultConfig() *Config {
	return &Config{
		Provider:     "openai",
		Model:        "gpt-4o",
		Temperature:  0.7,
		MaxTokens:    4096,
		Approval:     ApprovalRead,
		CostBudget:   10.00, // $10 default budget
		ContextBudget: 30000,
	}
}

// Load reads config from .ezhilan/config/config.yaml.
// Returns DefaultConfig if the file doesn't exist.
func Load(ezhDir string) (*Config, error) {
	path := filepath.Join(ezhDir, "config", "config.yaml")

	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return DefaultConfig(), nil
	}
	if err != nil {
		return nil, err
	}

	cfg := DefaultConfig()
	if err := yaml.Unmarshal(b, cfg); err != nil {
		return nil, err
	}

	// Validate
	if cfg.Provider == "" {
		return nil, errors.New("config: provider is required")
	}
	if cfg.Model == "" {
		return nil, errors.New("config: model is required")
	}
	if cfg.Approval == "" {
		cfg.Approval = ApprovalRead
	}
	if cfg.CostBudget <= 0 {
		cfg.CostBudget = 10.00
	}
	if cfg.ContextBudget <= 0 {
		cfg.ContextBudget = 30000
	}

	return cfg, nil
}

// Save writes the config to .ezhilan/config/config.yaml.
func Save(cfg *Config, ezhDir string) error {
	path := filepath.Join(ezhDir, "config", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// CostTracker tracks cumulative cost and checks against budget.
type CostTracker struct {
	budget    float64
	spent     float64
	inputTok  int
	outputTok int
	mu        sync.Mutex
}

// NewCostTracker creates a cost tracker with the given budget.
func NewCostTracker(budget float64) *CostTracker {
	return &CostTracker{budget: budget}
}

// Add records token usage and updates cost.
func (t *CostTracker) Add(input, output int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.inputTok += input
	t.outputTok += output
	// GPT-4o class pricing: $3/1M input, $15/1M output
	t.spent += float64(input)*3.00/1_000_000 + float64(output)*15.00/1_000_000
}

// Spent returns the total cost in USD.
func (t *CostTracker) Spent() float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.spent
}

// InputTokens returns cumulative input tokens.
func (t *CostTracker) InputTokens() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.inputTok
}

// OutputTokens returns cumulative output tokens.
func (t *CostTracker) OutputTokens() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.outputTok
}

// OverBudget returns true if spending exceeds the budget.
func (t *CostTracker) OverBudget() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.budget > 0 && t.spent >= t.budget
}

// Remaining returns the remaining budget in USD.
func (t *CostTracker) Remaining() float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	rem := t.budget - t.spent
	if rem < 0 {
		return 0
	}
	return rem
}

// ApprovalGate decides whether a tool call needs user approval.
type ApprovalGate struct {
	policy ApprovalPolicy
}

// NewApprovalGate creates an approval gate with the given policy.
func NewApprovalGate(policy ApprovalPolicy) *ApprovalGate {
	return &ApprovalGate{policy: policy}
}

// RequiresApproval returns true if the tool call needs user approval.
func (g *ApprovalGate) RequiresApproval(toolName string) bool {
	switch g.policy {
	case ApprovalAuto:
		return false
	case ApprovalAll:
		return true
	case ApprovalRead:
		// Read-only tools are auto-approved; everything else needs approval
		return !isReadOnly(toolName)
	default:
		return true
	}
}

func isReadOnly(toolName string) bool {
	readOnly := map[string]bool{
		"read_file": true,
		"shell":     false, // shell can modify state
	}
	// MCP namespaced tools - check if it's a read-like tool
	for prefix := range map[string]bool{
		"read_":  true,
		"list_":  true,
		"get_":   true,
		"find_":  true,
		"grep_":  true,
		"cat_":   true,
		"head_":  true,
		"tail_":  true,
		"ls_":    true,
		"pwd_":   true,
		"which_": true,
	} {
		if strings.HasPrefix(toolName, prefix) {
			return true
		}
	}
	return readOnly[toolName]
}

// Compile-time check that Config is usable.
var _ = DefaultConfig
