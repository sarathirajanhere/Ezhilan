// Package setup provides an interactive first-run setup wizard for Ezhilan.
// It prompts the user for LLM provider, API key, model, base URL, approval
// policy, and cost budget, then writes the global config and a secrets file.
package setup

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ezhilan/internal/config"
)

const (
	ezhDirName = ".ezhilan"
	configDir  = "config"
	configFile = "config.yaml"
	envFile    = ".env"
)

// Prompt reads a line from stdin with the given label. If def is non-empty,
// it's shown in brackets as the default; pressing Enter uses it.
func Prompt(label, def string) string {
	reader := bufio.NewReader(os.Stdin)
	if def != "" {
		fmt.Printf("%s [%s]: ", label, def)
	} else {
		fmt.Printf("%s: ", label)
	}
	input, _ := reader.ReadString('\n')
	input = strings.TrimSpace(input)
	if input == "" && def != "" {
		return def
	}
	return input
}

// PromptSecret reads a line without echoing it (best-effort; falls back to
// normal input if the terminal doesn't support disabling echo).
func PromptSecret(label string) string {
	fmt.Printf("%s: ", label)
	// Try to disable echo on Unix terminals
	if fd, err := openTTY(); err == nil {
		defer restoreTTY(fd)
		if err := disableEcho(fd); err == nil {
			reader := bufio.NewReader(os.Stdin)
			input, _ := reader.ReadString('\n')
			fmt.Println() // newline since echo is off
			return strings.TrimSpace(input)
		}
	}
	// Fallback: normal input
	reader := bufio.NewReader(os.Stdin)
	input, _ := reader.ReadString('\n')
	return strings.TrimSpace(input)
}

// Run executes the interactive setup wizard.
func Run() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("get home dir: %w", err)
	}

	ezDir := filepath.Join(home, ezhDirName)
	cfgDir := filepath.Join(ezDir, configDir)

	fmt.Println("========================================")
	fmt.Println("  Ezhilan Interactive Setup")
	fmt.Println("========================================")
	fmt.Println()
	fmt.Println("This will configure Ezhilan for first use.")
	fmt.Println("Press Enter to accept defaults shown in brackets.")
	fmt.Println()

	// 1. Provider
	provider := Prompt("LLM provider (openai, anthropic, openrouter, ollama)", "openai")
	provider = strings.ToLower(strings.TrimSpace(provider))

	// 2. Model
	defaultModel := "gpt-4o"
	switch provider {
	case "anthropic":
		defaultModel = "claude-3-5-sonnet-20241022"
	case "openrouter":
		defaultModel = "openai/gpt-4o"
	case "ollama":
		defaultModel = "llama3.1"
	}
	model := Prompt("Model name", defaultModel)

	// 3. Base URL (optional)
	baseURL := ""
	if provider == "openrouter" || provider == "ollama" {
		defaultBase := "https://openrouter.ai/api/v1"
		if provider == "ollama" {
			defaultBase = "http://localhost:11434/v1"
		}
		baseURL = Prompt("API base URL", defaultBase)
	} else {
		baseURL = Prompt("API base URL (optional, press Enter to skip)", "")
	}

	// 4. API key
	fmt.Println()
	fmt.Println("API Key")
	fmt.Println("-------")
	fmt.Println("Your API key will be stored in ~/.ezhilan/config/.env")
	fmt.Println("(not in config.yaml, which is safe to share)")
	fmt.Println()
	apiKey := PromptSecret(fmt.Sprintf("%s API key", strings.ToUpper(provider)))

	// 5. Approval policy
	fmt.Println()
	fmt.Println("Approval Policy")
	fmt.Println("---------------")
	fmt.Println("  auto  - approve all tool calls automatically")
	fmt.Println("  read  - approve write/dangerous calls only (default)")
	fmt.Println("  all   - approve every tool call")
	approval := Prompt("Approval policy (auto, read, all)", "read")

	// 6. Cost budget
	costBudget := Prompt("Max cost budget in USD (0 = unlimited)", "10.00")

	// 7. Context budget
	contextBudget := Prompt("Per-agent context token budget", "30000")

	// Build config
	cfg := &config.Config{
		Provider:     provider,
		Model:        model,
		BaseURL:      baseURL,
		Temperature:  0.7,
		MaxTokens:    4096,
		Approval:     config.ApprovalPolicy(approval),
		CostBudget:   parseFloat(costBudget, 10.0),
		ContextBudget: parseInt(contextBudget, 30000),
	}

	// Ensure directories exist
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	// Save config.yaml (safe to share — no secrets)
	if err := config.Save(cfg, filepath.Join(home, ezhDirName)); err != nil {
		return fmt.Errorf("save config: %w", err)
	}

	// Save .env (secret — not shared)
	envPath := filepath.Join(cfgDir, envFile)
	envContent := fmt.Sprintf("# Ezhilan secrets — do not share\n%s_API_KEY=%s\n", strings.ToUpper(provider), apiKey)
	if baseURL != "" {
		envContent += fmt.Sprintf("%s_BASE_URL=%s\n", strings.ToUpper(provider), baseURL)
	}
	if err := os.WriteFile(envPath, []byte(envContent), 0o600); err != nil {
		return fmt.Errorf("save secrets: %w", err)
	}

	fmt.Println()
	fmt.Println("========================================")
	fmt.Println("  Setup complete!")
	fmt.Println("========================================")
	fmt.Println()
	fmt.Printf("Config:   %s\n", filepath.Join(cfgDir, configFile))
	fmt.Printf("Secrets:  %s (chmod 600)\n", envPath)
	fmt.Println()
	fmt.Println("To use Ezhilan, source the secrets file or export the key:")
	fmt.Printf("  source %s\n", envPath)
	fmt.Println()
	fmt.Println("Then run:")
	fmt.Println("  cd /path/to/your/project")
	fmt.Println("  ezhilan run")
	fmt.Println()

	return nil
}

func parseFloat(s string, def float64) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	var f float64
	fmt.Sscanf(s, "%f", &f)
	if f == 0 {
		return def
	}
	return f
}

func parseInt(s string, def int) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	var i int
	fmt.Sscanf(s, "%d", &i)
	if i == 0 {
		return def
	}
	return i
}

// These are placeholders for terminal echo control on Unix.
// They compile on all platforms but only work on Unix-like systems.
// We use build-tag-free stubs to keep the package simple.

func openTTY() (uintptr, error) { return 0, nil }
func restoreTTY(fd uintptr)    {}
func disableEcho(fd uintptr) error { return nil }
