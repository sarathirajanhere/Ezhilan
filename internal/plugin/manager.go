package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Plugin defines the interface that all Ezhilan plugins must implement.
// Plugins communicate with the host via JSON-RPC over stdin/stdout.
type Plugin interface {
	Name() string
	Version() string
	Description() string
	Init(config map[string]string) error
	Execute(command string, args map[string]string) (string, error)
	Shutdown() error
}

// Manifest describes a plugin.
type Manifest struct {
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Executable  string   `json:"executable"`     // path to plugin executable
	Permissions []string `json:"permissions"`    // required permissions
	Author      string   `json:"author,omitempty"`
	Homepage    string   `json:"homepage,omitempty"`
}

// Permission represents a capability a plugin can request.
type Permission string

const (
	PermReadFile     Permission = "read_file"
	PermWriteFile    Permission = "write_file"
	PermShellExec    Permission = "shell_exec"
	PermNetwork      Permission = "network"
	PermSystemInfo   Permission = "system_info"
	PermLLMCall      Permission = "llm_call"
	PermAll          Permission = "*"
)

// PluginInstance represents a running plugin.
type PluginInstance struct {
	Manifest   Manifest
	Process    *exec.Cmd
	Stdin      *json.Encoder
	Stdout     *json.Decoder
	Enabled    bool
	StartedAt  time.Time
	mu         sync.Mutex
}

// Manager manages plugin discovery, loading, and lifecycle.
type Manager struct {
	mu          sync.RWMutex
	plugins     map[string]*PluginInstance   // name -> instance
	manifests   map[string]*Manifest         // name -> manifest
	pluginDir   string
	hostAPI     HostAPI
	grantedPerms map[string]map[Permission]bool // plugin name -> granted permissions
}

// HostAPI provides functions that plugins can call.
type HostAPI struct {
	ReadFile     func(path string) (string, error)
	WriteFile    func(path string, content string) error
	ShellExec    func(command string) (string, error)
	Log          func(level, message string)
	SystemInfo   func() map[string]string
}

// NewManager creates a new plugin manager.
func NewManager(pluginDir string, hostAPI HostAPI) *Manager {
	return &Manager{
		plugins:     make(map[string]*PluginInstance),
		manifests:   make(map[string]*Manifest),
		pluginDir:   pluginDir,
		hostAPI:     hostAPI,
		grantedPerms: make(map[string]map[Permission]bool),
	}
}

// LoadManifest loads a plugin manifest from a JSON file.
func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	if manifest.Name == "" || manifest.Version == "" || manifest.Executable == "" {
		return nil, fmt.Errorf("invalid manifest: name, version, and executable are required")
	}
	return &manifest, nil
}

// Discover scans the plugin directory for manifests and loads them.
func (m *Manager) Discover() ([]*Manifest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var discovered []*Manifest

	entries, err := os.ReadDir(m.pluginDir)
	if err != nil {
		if os.IsNotExist(err) {
			return discovered, nil // no plugin dir yet
		}
		return nil, err
	}

	for _, entry := range entries {
		if entry.IsDir() {
			// Check for manifest.json in subdirectory
			manifestPath := filepath.Join(m.pluginDir, entry.Name(), "manifest.json")
			if _, err := os.Stat(manifestPath); err == nil {
				manifest, err := LoadManifest(manifestPath)
				if err != nil {
					continue // skip invalid manifests
				}
				// Override executable path to be relative to plugin dir
				if !filepath.IsAbs(manifest.Executable) {
					manifest.Executable = filepath.Join(m.pluginDir, entry.Name(), manifest.Executable)
				}
				m.manifests[manifest.Name] = manifest
				discovered = append(discovered, manifest)
			}
		} else if entry.Name() == "manifest.json" {
			manifest, err := LoadManifest(filepath.Join(m.pluginDir, entry.Name()))
			if err != nil {
				continue
			}
			m.manifests[manifest.Name] = manifest
			discovered = append(discovered, manifest)
		}
	}

	return discovered, nil
}

// GetManifests returns all discovered manifests.
func (m *Manager) GetManifests() []*Manifest {
	m.mu.RLock()
	defer m.mu.RUnlock()

	manifests := make([]*Manifest, 0, len(m.manifests))
	for _, man := range m.manifests {
		manifests = append(manifests, man)
	}
	return manifests
}

// GetManifest returns a manifest by name.
func (m *Manager) GetManifest(name string) (*Manifest, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	man, ok := m.manifests[name]
	return man, ok
}

// Start loads and starts a plugin process.
func (m *Manager) Start(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.plugins[name]; exists {
		return fmt.Errorf("plugin %s already started", name)
	}

	manifest, ok := m.manifests[name]
	if !ok {
		return fmt.Errorf("plugin %s not found", name)
	}

	// Check permissions
	perms := make(map[Permission]bool)
	for _, p := range manifest.Permissions {
		perms[Permission(p)] = true
	}
	m.grantedPerms[name] = perms

	cmd := exec.Command(manifest.Executable)
	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdin pipe: %w", err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start plugin: %w", err)
	}

	instance := &PluginInstance{
		Manifest:   *manifest,
		Process:    cmd,
		Stdin:      json.NewEncoder(stdinPipe),
		Stdout:     json.NewDecoder(stdoutPipe),
		Enabled:    true,
		StartedAt:  time.Now(),
	}

	// Send init handshake
	initResp, err := instance.sendCommand("init", map[string]string{})
	if err != nil {
		cmd.Process.Kill()
		return fmt.Errorf("plugin init failed: %w", err)
	}
	_ = initResp

	m.plugins[name] = instance
	return nil
}

// sendCommand sends a JSON-RPC command to the plugin and waits for response.
func (p *PluginInstance) sendCommand(command string, args map[string]string) (map[string]interface{}, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	request := map[string]interface{}{
		"command": command,
		"args":    args,
	}
	if err := p.Stdin.Encode(request); err != nil {
		return nil, err
	}

	var response map[string]interface{}
	if err := p.Stdout.Decode(&response); err != nil {
		return nil, err
	}

	if errVal, ok := response["error"]; ok {
		return nil, fmt.Errorf("plugin error: %v", errVal)
	}
	return response, nil
}

// Execute runs a command on a started plugin.
func (m *Manager) Execute(name, command string, args map[string]string) (string, error) {
	m.mu.RLock()
	instance, ok := m.plugins[name]
	m.mu.RUnlock()

	if !ok {
		return "", fmt.Errorf("plugin %s not started", name)
	}

	if !instance.Enabled {
		return "", fmt.Errorf("plugin %s is disabled", name)
	}

	// Check plugin has permission for this command
	if !m.checkPermission(name, command) {
		return "", fmt.Errorf("plugin %s does not have permission for command: %s", name, command)
	}

	resp, err := instance.sendCommand(command, args)
	if err != nil {
		return "", err
	}

	if result, ok := resp["result"]; ok {
		return fmt.Sprintf("%v", result), nil
	}
	return "", nil
}

// checkPermission verifies a plugin has permission for a command.
func (m *Manager) checkPermission(pluginName, command string) bool {
	perms, ok := m.grantedPerms[pluginName]
	if !ok {
		return false
	}
	if perms[PermAll] {
		return true
	}
	// Map command to permission
	perm := Permission(command)
	if perms[perm] {
		return true
	}
	return false
}

// Enable enables a plugin.
func (m *Manager) Enable(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	instance, ok := m.plugins[name]
	if !ok {
		return fmt.Errorf("plugin %s not found", name)
	}
	instance.Enabled = true
	return nil
}

// Disable disables a plugin.
func (m *Manager) Disable(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	instance, ok := m.plugins[name]
	if !ok {
		return fmt.Errorf("plugin %s not found", name)
	}
	instance.Enabled = false
	return nil
}

// Stop stops a plugin process.
func (m *Manager) Stop(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	instance, ok := m.plugins[name]
	if !ok {
		return fmt.Errorf("plugin %s not found", name)
	}

	if instance.Process != nil && instance.Process.ProcessState == nil {
		instance.sendCommand("shutdown", nil)
		if instance.Process.Process != nil {
			instance.Process.Process.Kill()
		}
	}

	instance.Enabled = false
	delete(m.plugins, name)
	delete(m.grantedPerms, name)
	return nil
}

// GetPlugins returns all running plugin instances.
func (m *Manager) GetPlugins() []*PluginInstance {
	m.mu.RLock()
	defer m.mu.RUnlock()

	instances := make([]*PluginInstance, 0, len(m.plugins))
	for _, inst := range m.plugins {
		instances = append(instances, inst)
	}
	return instances
}

// IsEnabled returns whether a plugin is enabled.
func (m *Manager) IsEnabled(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	instance, ok := m.plugins[name]
	if !ok {
		return false
	}
	return instance.Enabled
}

// Stats returns plugin manager statistics.
type Stats struct {
	Discovered  int `json:"discovered"`
	Started     int `json:"started"`
	Enabled     int `json:"enabled"`
	Disabled    int `json:"disabled"`
}

// Stats returns plugin manager statistics.
func (m *Manager) Stats() Stats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	enabled := 0
	disabled := 0
	for _, inst := range m.plugins {
		if inst.Enabled {
			enabled++
		} else {
			disabled++
		}
	}

	return Stats{
		Discovered: len(m.manifests),
		Started:    len(m.plugins),
		Enabled:    enabled,
		Disabled:   disabled,
	}
}

// EnsureDir creates the plugin directory if it doesn't exist.
func EnsureDir(dir string) error {
	return os.MkdirAll(dir, 0o755)
}

// String returns a string representation of a permission.
func (p Permission) String() string {
	return string(p)
}

// HasPermission checks if a plugin manifest includes a specific permission.
func (manifest *Manifest) HasPermission(perm Permission) bool {
	for _, p := range manifest.Permissions {
		if Permission(p) == perm || Permission(p) == PermAll {
			return true
		}
	}
	return false
}

// SanitizeExecutablePath ensures the executable path is safe (no path traversal).
func SanitizeExecutablePath(baseDir, execPath string) (string, error) {
	if filepath.IsAbs(execPath) {
		return execPath, nil
	}
	joined := filepath.Join(baseDir, execPath)
	// Resolve and check for path traversal
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.Abs(joined)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(resolved, absBase) {
		return "", fmt.Errorf("executable path escapes plugin directory: %s", execPath)
	}
	return resolved, nil
}
