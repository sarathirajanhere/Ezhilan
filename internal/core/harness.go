package core

import (
	"fmt"
	"os"
	"path/filepath"

	"ezhilan/internal/config"
	"ezhilan/internal/providers"
)

// NewDefaultProvider returns the first available LLM provider based on
// configured API keys. OpenAI takes priority; Anthropic is the fallback.
func NewDefaultProvider() (providers.Provider, error) {
	if os.Getenv("OPENAI_API_KEY") != "" {
		return providers.NewOpenAI("", ""), nil
	}
	if os.Getenv("ANTHROPIC_API_KEY") != "" {
		return providers.NewAnthropic(""), nil
	}
	return nil, fmt.Errorf("no LLM provider configured: set OPENAI_API_KEY or ANTHROPIC_API_KEY")
}

// InitProject scaffolds an .ezhilan/ directory in the current working directory
// so the harness has a place for session transcripts, configs, and checkpoints.
func InitProject() error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}

	ezDir := filepath.Join(dir, ".ezhilan")
	for _, sub := range []string{"sessions", "checkpoints", "config"} {
		if err := os.MkdirAll(filepath.Join(ezDir, sub), 0o755); err != nil {
			return err
		}
	}

	// Write default config.yaml
	cfg := config.DefaultConfig()
	if err := config.Save(cfg, ezDir); err != nil {
		return err
	}

	fmt.Printf("Ezhilan initialized at %s\n", ezDir)
	fmt.Printf("Config written to %s/config.yaml\n", ezDir)
	return nil
}

// Run starts the Ezhilan harness in interactive mode.
func Run() error {
	fmt.Println("Ezhilan harness v0.1.0")
	fmt.Println("Use 'ezhilan --cmd init' to scaffold a project, or 'ezhilan --cmd version' for the build.")
	return nil
}
