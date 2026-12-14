package mcp

import (
	"errors"
	"reflect"
	"testing"
)

// mockClient is a test double for ClientInterface.
type mockClient struct {
	tools     []Tool
	callFn    func(name string, args map[string]interface{}) (string, error)
	callCount int
	lastName  string
	lastArgs  map[string]interface{}
}

func (m *mockClient) CallTool(name string, args map[string]interface{}) (string, error) {
	m.callCount++
	m.lastName = name
	m.lastArgs = args
	if m.callFn != nil {
		return m.callFn(name, args)
	}
	return "mock result for " + name, nil
}

func (m *mockClient) ListTools() ([]Tool, error) {
	return m.tools, nil
}

func (m *mockClient) Close() error {
	return nil
}

func TestMCPToolWrap(t *testing.T) {
	mc := &mockClient{
		tools: []Tool{
			{
				Name:        "reverse",
				Description: "Reverse text",
				InputSchema: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{"text": map[string]interface{}{"type": "string"}},
					"required":   []interface{}{"text"},
				},
			},
		},
		callFn: func(name string, args map[string]interface{}) (string, error) {
			text, _ := args["text"].(string)
			// Reverse the string
			runes := []rune(text)
			for i, j := 0, len(runes)-1; i < j; i, j = i+1, j-1 {
				runes[i], runes[j] = runes[j], runes[i]
			}
			return string(runes), nil
		},
	}

	mt := &MCPTool{serverName: "test", client: mc, def: mc.tools[0]}

	if mt.Name() != "test/reverse" {
		t.Fatalf("expected namespaced name 'test/reverse', got %s", mt.Name())
	}

	def := mt.ToolDef()
	if def.Name != "test/reverse" {
		t.Fatalf("expected tool def name 'test/reverse', got %s", def.Name)
	}

	result, err := mt.Exec(map[string]string{"text": "hello"})
	if err != nil {
		t.Fatalf("exec: %v", err)
	}
	if result != "olleh" {
		t.Fatalf("expected 'olleh', got %q", result)
	}

	if mc.callCount != 1 || mc.lastName != "reverse" {
		t.Fatalf("expected 1 call to reverse, got %d calls to %s", mc.callCount, mc.lastName)
	}

	t.Log("PASS: MCPTool wrapping works with mock client")
}

func TestMCPToolMissingRequiredArg(t *testing.T) {
	mc := &mockClient{
		tools: []Tool{
			{
				Name:        "echo",
				Description: "Echo",
				InputSchema: map[string]interface{}{
					"type":       "object",
					"properties": map[string]interface{}{"message": map[string]interface{}{"type": "string"}},
					"required":   []interface{}{"message"},
				},
			},
		},
	}

	mt := &MCPTool{serverName: "test", client: mc, def: mc.tools[0]}

	_, err := mt.Exec(map[string]string{})
	if err == nil {
		t.Fatal("expected error for missing required argument")
	}
	if !errors.Is(err, nil) && err.Error() != "mcp tool test/echo: missing required argument message" {
		t.Fatalf("unexpected error: %v", err)
	}

	t.Log("PASS: missing required arg detected")
}

func TestMCPManagerToolDefs(t *testing.T) {
	m := &Manager{
		clients: make(map[string]ClientInterface),
		tools:   make(map[string]*MCPTool),
	}

	m.tools["fs/read_file"] = &MCPTool{
		serverName: "fs",
		def: Tool{
			Name:        "read_file",
			Description: "Read a file",
			InputSchema: map[string]interface{}{
				"type":       "object",
				"properties": map[string]interface{}{"path": map[string]interface{}{"type": "string"}},
				"required":   []interface{}{"path"},
			},
		},
	}

	defs := m.ToolDefs()
	if len(defs) != 1 || defs[0].Name != "fs/read_file" {
		t.Fatalf("unexpected tool defs: %+v", defs)
	}

	t.Log("PASS: Manager ToolDefs works")
}

var _ = reflect.DeepEqual
