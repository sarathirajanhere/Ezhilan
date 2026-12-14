package main

import (
	"os"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	// Create a temp config file
	tmp := t.TempDir()
	path := tmp + "/config.yaml"
	content := "api_key=secret123\ntimeout=60\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	c, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.APIKey != "secret123" {
		t.Errorf("APIKey = %q, want %q", c.APIKey, "secret123")
	}
	if c.Timeout != 60 {
		t.Errorf("Timeout = %d, want %d", c.Timeout, 60)
	}
}

func TestParseConfig(t *testing.T) {
	data := "api_key=testkey\ntimeout=120\n"
	c, err := ParseConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	if c.APIKey != "testkey" {
		t.Errorf("APIKey = %q, want %q", c.APIKey, "testkey")
	}
	if c.Timeout != 120 {
		t.Errorf("Timeout = %d, want %d", c.Timeout, 120)
	}
}

func TestValidate(t *testing.T) {
	// Valid config
	if err := Validate(Config{APIKey: "key", Timeout: 10}); err != nil {
		t.Errorf("Validate valid config: %v", err)
	}

	// Empty API key
	if err := Validate(Config{APIKey: "", Timeout: 10}); err == nil {
		t.Error("Validate empty API key should fail")
	}

	// Zero timeout
	if err := Validate(Config{APIKey: "key", Timeout: 0}); err == nil {
		t.Error("Validate zero timeout should fail")
	}
}