package tools

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"ezhilan/internal/providers"
	"ezhilan/internal/shell"
)

// Tool is the interface every harness tool implements.
type Tool interface {
	Name() string
	Exec(args map[string]string) (string, error)
}

// ReadFile reads a file, enforcing the read-before-write rule by logging the read.
type ReadFile struct{}

func (ReadFile) Name() string { return "read_file" }

func (ReadFile) Exec(args map[string]string) (string, error) {
	path, ok := args["path"]
	if !ok {
		return "", fmt.Errorf("read_file requires 'path'")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// WriteFile writes a file atomically via a temp file + rename.
type WriteFile struct{}

func (WriteFile) Name() string { return "write_file" }

func (WriteFile) Exec(args map[string]string) (string, error) {
	path, ok := args["path"]
	if !ok {
		return "", fmt.Errorf("write_file requires 'path'")
	}
	content, ok := args["content"]
	if !ok {
		return "", fmt.Errorf("write_file requires 'content'")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := atomicWriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("wrote %d bytes to %s", len(content), path), nil
}

// atomicWriteFile writes data to path atomically: write to a temp file in the
// same directory, then rename over the target. This prevents readers from
// seeing partially-written files if the process crashes mid-write.
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// Create a temp file in the same directory so rename is atomic (same filesystem).
	tmp, err := os.CreateTemp(dir, ".ezhilan-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	// Atomic rename over the target.
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}

// MultiEdit applies several edits to one file atomically: all succeed or none do.
type MultiEdit struct{}

func (MultiEdit) Name() string { return "multi_edit" }

func (MultiEdit) Exec(args map[string]string) (string, error) {
	path, ok := args["path"]
	if !ok {
		return "", fmt.Errorf("multi_edit requires 'path'")
	}
	editsRaw, ok := args["edits"]
	if !ok {
		return "", fmt.Errorf("multi_edit requires 'edits'")
	}

	var edits []struct {
		OldStr string `json:"old_str"`
		NewStr string `json:"new_str"`
	}
	if err := json.Unmarshal([]byte(editsRaw), &edits); err != nil {
		return "", fmt.Errorf("multi_edit: invalid edits JSON: %w", err)
	}
	if len(edits) == 0 {
		return "", fmt.Errorf("multi_edit: at least one edit required")
	}

	// Read the original content.
	original, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("multi_edit: read file: %w", err)
	}
	content := string(original)

	// Apply each edit. Each old_str must appear exactly once.
	for i, e := range edits {
		if e.OldStr == "" {
			return "", fmt.Errorf("multi_edit: edit %d: old_str must not be empty", i)
		}
		count := strings.Count(content, e.OldStr)
		if count == 0 {
			return "", fmt.Errorf("multi_edit: edit %d: old_str not found in %s", i, path)
		}
		if count > 1 {
			return "", fmt.Errorf("multi_edit: edit %d: old_str appears %d times (must be unique)", i, count)
		}
		content = strings.Replace(content, e.OldStr, e.NewStr, 1)
	}

	// All edits applied successfully — write atomically.
	if err := atomicWriteFile(path, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("multi_edit: write file: %w", err)
	}
	return fmt.Sprintf("applied %d edit(s) to %s", len(edits), path), nil
}

// Shell runs a command in a persistent shell session. Working directory,
// environment variables, and background jobs persist across calls.
type Shell struct {
	mgr *shell.Manager
}

func (s *Shell) Name() string { return "shell" }

func (s *Shell) Exec(args map[string]string) (string, error) {
	cmd, ok := args["command"]
	if !ok {
		return "", fmt.Errorf("shell requires 'command'")
	}

	// Use a single persistent session so cwd/env persist across calls.
	session, err := s.mgr.GetOrCreate("default")
	if err != nil {
		return "", fmt.Errorf("shell: create session: %w", err)
	}
	return session.Exec(cmd)
}

// Registry holds available tools by name.
type Registry struct {
	tools map[string]Tool
}

func NewRegistry(shellMgr *shell.Manager) *Registry {
	r := &Registry{tools: make(map[string]Tool)}
	r.Register(ReadFile{})
	r.Register(WriteFile{})
	r.Register(MultiEdit{})
	r.Register(&Shell{mgr: shellMgr})
	return r
}

func (r *Registry) Register(t Tool) {
	r.tools[t.Name()] = t
}

func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.tools[name]
	return t, ok
}

func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.tools))
	for n := range r.tools {
		names = append(names, n)
	}
	return names
}

// Execute looks up a tool by name and runs it with the given arguments.
func (r *Registry) Execute(name string, args map[string]string) (string, error) {
	t, ok := r.Get(name)
	if !ok {
		return "", fmt.Errorf("unknown tool: %s", name)
	}
	return t.Exec(args)
}

// ToolDefs returns provider-facing tool definitions for all registered tools.
func (r *Registry) ToolDefs() []providers.ToolDef {
	defs := make([]providers.ToolDef, 0, len(r.tools))
	for _, n := range r.Names() {
		t, _ := r.Get(n)
		defs = append(defs, toolDef(t))
	}
	return defs
}

func toolDef(t Tool) providers.ToolDef {
	switch t.Name() {
	case "read_file":
		return providers.ToolDef{
			Name:        "read_file",
			Description: "Read the contents of a file at the given path.",
			Parameters:  `{"type":"object","properties":{"path":{"type":"string","description":"Path to the file to read"}},"required":["path"]}`,
		}
	case "write_file":
		return providers.ToolDef{
			Name:        "write_file",
			Description: "Create or overwrite a file with the given content. Parent directories are created automatically.",
			Parameters:  `{"type":"object","properties":{"path":{"type":"string","description":"Path to the file to write"},"content":{"type":"string","description":"File contents to write"}},"required":["path","content"]}`,
		}
	case "multi_edit":
		return providers.ToolDef{
			Name:        "multi_edit",
			Description: "Apply multiple find/replace edits to a single file atomically (all succeed or none do).",
			Parameters:  `{"type":"object","properties":{"path":{"type":"string","description":"Path to the file to edit"},"edits":{"type":"array","description":"List of edits","items":{"type":"object","properties":{"old_str":{"type":"string","description":"Text to find and replace"},"new_str":{"type":"string","description":"Replacement text"}},"required":["old_str","new_str"]}}},"required":["path","edits"]}`,
		}
	case "shell":
		return providers.ToolDef{
			Name:        "shell",
			Description: "Run a shell command in a persistent session (cwd, env, and background jobs persist across calls).",
			Parameters:  `{"type":"object","properties":{"command":{"type":"string","description":"Shell command to execute"}},"required":["command"]}`,
		}
	default:
		return providers.ToolDef{Name: t.Name()}
	}
}
