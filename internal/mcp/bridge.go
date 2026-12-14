package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"ezhilan/internal/providers"
)

// ServerConfig is a single MCP server connection definition.
type ServerConfig struct {
	Name    string            `json:"name"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	URL     string            `json:"url,omitempty"`
}

// Manager loads MCP server configs and bridges their tools into the Ezhilan tool registry.
type Manager struct {
	clients map[string]ClientInterface
	tools   map[string]*MCPTool // namespaced tool name -> tool
}

// MCPTool wraps an MCP server tool as an Ezhilan Tool.
type MCPTool struct {
	serverName string
	client     ClientInterface
	def        Tool
}

// Name returns the namespaced tool name (e.g. "filesystem/read_file").
func (t *MCPTool) Name() string {
	return t.serverName + "/" + t.def.Name
}

// Exec calls the MCP tool with the given arguments.
func (t *MCPTool) Exec(args map[string]string) (string, error) {
	arguments := make(map[string]interface{})
	if schema, ok := t.def.InputSchema["properties"].(map[string]interface{}); ok {
		required, _ := t.def.InputSchema["required"].([]interface{})
		for name, prop := range schema {
			propMap, _ := prop.(map[string]interface{})
			propType, _ := propMap["type"].(string)
			val, ok := args[name]
			if !ok {
				if contains(required, name) {
					return "", fmt.Errorf("mcp tool %s: missing required argument %s", t.Name(), name)
				}
				continue
			}
			arguments[name] = coerceValue(val, propType)
		}
	}
	// Pass through any extra args not in schema.
	for k, v := range args {
		if _, exists := arguments[k]; !exists {
			arguments[k] = v
		}
	}

	result, err := t.client.CallTool(t.def.Name, arguments)
	if err != nil {
		return "", err
	}
	return result, nil
}

// ToolDef returns the provider-facing tool definition.
func (t *MCPTool) ToolDef() providers.ToolDef {
	params := map[string]interface{}{
		"type":       "object",
		"properties": t.def.InputSchema,
	}
	if req, ok := t.def.InputSchema["required"]; ok {
		params["required"] = req
	}
	b, _ := json.Marshal(params)
	return providers.ToolDef{
		Name:        t.Name(),
		Description: t.def.Description,
		Parameters:  string(b),
	}
}

// coerceValue converts a string argument to the type expected by the schema.
func coerceValue(val string, propType string) interface{} {
	switch propType {
	case "boolean":
		return val == "true" || val == "1"
	default:
		return val
	}
}

func contains(list []interface{}, item string) bool {
	for _, v := range list {
		if s, ok := v.(string); ok && s == item {
			return true
		}
	}
	return false
}

// LoadServers reads MCP server configs from .ezhilan/config/servers.json.
func LoadServers(ezhDir string) ([]ServerConfig, error) {
	path := filepath.Join(ezhDir, "config", "servers.json")
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var raw struct {
		Servers []ServerConfig `json:"servers"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return nil, err
	}
	return raw.Servers, nil
}

// NewManager connects to all configured MCP servers and bridges their tools.
func NewManager(ezhDir string) (*Manager, error) {
	configs, err := LoadServers(ezhDir)
	if err != nil {
		return nil, err
	}

	m := &Manager{
		clients: make(map[string]ClientInterface),
		tools:   make(map[string]*MCPTool),
	}

	for _, cfg := range configs {
		var client ClientInterface
		if cfg.URL != "" {
			client, err = NewHTTPClient(cfg.URL)
			if err != nil {
				fmt.Fprintf(os.Stderr, "mcp: skipping server %s: %v\n", cfg.Name, err)
				continue
			}
		} else {
			client, err = NewClient(cfg.Command, cfg.Args)
			if err != nil {
				fmt.Fprintf(os.Stderr, "mcp: skipping server %s: %v\n", cfg.Name, err)
				continue
			}
		}
		m.clients[cfg.Name] = client

		mt, err := client.ListTools()
		if err != nil {
			fmt.Fprintf(os.Stderr, "mcp: server %s tools/list failed: %v\n", cfg.Name, err)
			continue
		}
		for _, t := range mt {
			mt := &MCPTool{serverName: cfg.Name, client: client, def: t}
			m.tools[mt.Name()] = mt
		}
	}
	return m, nil
}

// ToolDefs returns provider-facing definitions for all bridged MCP tools.
func (m *Manager) ToolDefs() []providers.ToolDef {
	defs := make([]providers.ToolDef, 0, len(m.tools))
	for _, t := range m.tools {
		defs = append(defs, t.ToolDef())
	}
	return defs
}

// Execute runs a bridged MCP tool by namespaced name.
func (m *Manager) Execute(name string, args map[string]string) (string, error) {
	t, ok := m.tools[name]
	if !ok {
		return "", fmt.Errorf("unknown mcp tool: %s", name)
	}
	return t.Exec(args)
}

// Close disconnects all MCP servers.
func (m *Manager) Close() error {
	for name, c := range m.clients {
		if err := c.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "mcp: error closing %s: %v\n", name, err)
		}
	}
	return nil
}
