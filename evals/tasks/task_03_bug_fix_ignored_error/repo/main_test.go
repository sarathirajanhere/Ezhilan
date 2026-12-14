package main

import (
	"os"
	"testing"
)

func TestReadFirstLine(t *testing.T) {
	// Write a temp file
	tmp := t.TempDir()
	path := tmp + "/test.txt"
	if err := os.WriteFile(path, []byte("hello\nworld\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := ReadFirstLine(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != "hello" {
		t.Errorf("ReadFirstLine(%q) = %q, want %q", path, got, "hello")
	}

	// Missing file should return an error, not silently return ""
	if _, err := ReadFirstLine(tmp + "/nope.txt"); err == nil {
		t.Error("ReadFirstLine(missing) should return an error")
	}
}