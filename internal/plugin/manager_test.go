package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadManifest(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "manifest.json")
	content := `{
		"name": "test-plugin",
		"version": "1.0.0",
		"description": "A test plugin",
		"executable": "plugin-bin",
		"permissions": ["read_file", "write_file"],
		"author": "test",
		"homepage": "https://example.com"
	}`
	if err := os.WriteFile(manifestPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	manifest, err := LoadManifest(manifestPath)
	if err != nil {
		t.Fatalf("load manifest: %v", err)
	}
	if manifest.Name != "test-plugin" {
		t.Errorf("expected name test-plugin, got %s", manifest.Name)
	}
	if manifest.Version != "1.0.0" {
		t.Errorf("expected version 1.0.0, got %s", manifest.Version)
	}
	if !manifest.HasPermission(PermReadFile) {
		t.Error("expected read_file permission")
	}
	if !manifest.HasPermission(PermWriteFile) {
		t.Error("expected write_file permission")
	}
	if manifest.HasPermission(PermShellExec) {
		t.Error("expected no shell_exec permission")
	}
	if manifest.HasPermission(PermAll) {
		t.Error("expected no all permission")
	}
}

func TestLoadManifestInvalid(t *testing.T) {
	dir := t.TempDir()
	manifestPath := filepath.Join(dir, "manifest.json")
	content := `{"name": "incomplete"}` // missing version and executable
	if err := os.WriteFile(manifestPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	_, err := LoadManifest(manifestPath)
	if err == nil {
		t.Error("expected error for invalid manifest")
	}
}

func TestNewManager(t *testing.T) {
	dir := t.TempDir()
	hostAPI := HostAPI{}
	m := NewManager(dir, hostAPI)
	if m == nil {
		t.Fatal("expected non-nil manager")
	}
	if m.plugins == nil {
		t.Error("expected plugins map to be initialized")
	}
	if m.manifests == nil {
		t.Error("expected manifests map to be initialized")
	}
}

func TestManagerDiscoverEmptyDir(t *testing.T) {
	dir := t.TempDir()
	hostAPI := HostAPI{}
	m := NewManager(dir, hostAPI)

	manifests, err := m.Discover()
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if len(manifests) != 0 {
		t.Errorf("expected 0 manifests, got %d", len(manifests))
	}
}

func TestManagerDiscoverWithManifest(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, "my-plugin")
	if err := os.MkdirAll(pluginDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	manifestContent := `{
		"name": "my-plugin",
		"version": "2.0.0",
		"description": "My test plugin",
		"executable": "my-plugin-bin",
		"permissions": ["read_file"]
	}`
	if err := os.WriteFile(filepath.Join(pluginDir, "manifest.json"), []byte(manifestContent), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}

	hostAPI := HostAPI{}
	m := NewManager(dir, hostAPI)

	manifests, err := m.Discover()
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if len(manifests) != 1 {
		t.Errorf("expected 1 manifest, got %d", len(manifests))
	}
	if manifests[0].Name != "my-plugin" {
		t.Errorf("expected name my-plugin, got %s", manifests[0].Name)
	}
	if manifests[0].Version != "2.0.0" {
		t.Errorf("expected version 2.0.0, got %s", manifests[0].Version)
	}

	// Check that manifest was stored
	man, ok := m.GetManifest("my-plugin")
	if !ok {
		t.Error("expected manifest to be stored")
	}
	if man.Executable != filepath.Join(pluginDir, "my-plugin-bin") {
		t.Errorf("expected executable path to be resolved to plugin dir, got %s", man.Executable)
	}
}

func TestManagerStats(t *testing.T) {
	dir := t.TempDir()
	hostAPI := HostAPI{}
	m := NewManager(dir, hostAPI)

	stats := m.Stats()
	if stats.Discovered != 0 {
		t.Errorf("expected 0 discovered, got %d", stats.Discovered)
	}
	if stats.Started != 0 {
		t.Errorf("expected 0 started, got %d", stats.Started)
	}
	if stats.Enabled != 0 {
		t.Errorf("expected 0 enabled, got %d", stats.Enabled)
	}
	if stats.Disabled != 0 {
		t.Errorf("expected 0 disabled, got %d", stats.Disabled)
	}
}

func TestManagerStartNonExistent(t *testing.T) {
	dir := t.TempDir()
	hostAPI := HostAPI{}
	m := NewManager(dir, hostAPI)

	err := m.Start("nonexistent")
	if err == nil {
		t.Error("expected error for starting non-existent plugin")
	}
}

func TestManagerGetPluginsEmpty(t *testing.T) {
	dir := t.TempDir()
	hostAPI := HostAPI{}
	m := NewManager(dir, hostAPI)

	plugins := m.GetPlugins()
	if len(plugins) != 0 {
		t.Errorf("expected 0 plugins, got %d", len(plugins))
	}
}

func TestManagerIsEnabled(t *testing.T) {
	dir := t.TempDir()
	hostAPI := HostAPI{}
	m := NewManager(dir, hostAPI)

	if m.IsEnabled("nonexistent") {
		t.Error("expected non-existent plugin to be disabled")
	}
}

func TestManifestHasPermission(t *testing.T) {
	manifest := &Manifest{
		Name:        "test",
		Version:     "1.0.0",
		Permissions: []string{"read_file"},
	}
	if !manifest.HasPermission(PermReadFile) {
		t.Error("expected read_file permission")
	}
	if manifest.HasPermission(PermAll) {
		t.Error("expected no * permission")
	}
	if manifest.HasPermission(PermShellExec) {
		t.Error("expected no shell_exec permission")
	}
}

func TestSanitizeExecutablePath(t *testing.T) {
	baseDir := "/home/user/ezhilan/plugins"

	// Absolute path should pass
	path, err := SanitizeExecutablePath(baseDir, "/usr/bin/my-plugin")
	if err != nil {
		t.Errorf("expected absolute path to be valid, got error: %v", err)
	}
	if path != "/usr/bin/my-plugin" {
		t.Errorf("expected path unchanged, got %s", path)
	}

	// Relative path within base dir should pass
	path, err = SanitizeExecutablePath(baseDir, "my-plugin/plugin-bin")
	if err != nil {
		t.Errorf("expected relative path to be valid, got error: %v", err)
	}
	expected := filepath.Join(baseDir, "my-plugin/plugin-bin")
	if path != expected {
		t.Errorf("expected %s, got %s", expected, path)
	}

	// Path traversal should fail
	_, err = SanitizeExecutablePath(baseDir, "../../etc/passwd")
	if err == nil {
		t.Error("expected error for path traversal")
	}
}

func TestPermissionString(t *testing.T) {
	if PermReadFile.String() != "read_file" {
		t.Errorf("expected 'read_file', got %s", PermReadFile.String())
	}
	if PermAll.String() != "*" {
		t.Errorf("expected '*', got %s", PermAll.String())
	}
}
