package main

import (
	"fmt"
	"os"
)

// Config holds application settings.
type Config struct {
	APIKey  string
	Timeout int
}

// LoadConfig reads configuration from a file path.
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	return ParseConfig(string(data))
}

// Validate checks that the config has required fields.
func Validate(c Config) error {
	if c.APIKey == "" {
		return fmt.Errorf("API key is required")
	}
	if c.Timeout <= 0 {
		return fmt.Errorf("timeout must be positive")
	}
	return nil
}

func main() {
	c, err := LoadConfig("config.yaml")
	if err != nil {
		fmt.Println("Error:", err)
		return
	}
	if err := Validate(c); err != nil {
		fmt.Println("Validation error:", err)
		return
	}
	fmt.Printf("Config loaded: APIKey=%s, Timeout=%d\n", c.APIKey, c.Timeout)
}