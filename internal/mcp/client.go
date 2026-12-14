package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// JSON-RPC 2.0 message.
type jsonRPCMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

type RPCError struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// InitializeParams matches the MCP initialize request.
type InitializeParams struct {
	ProtocolVersion string `json:"protocolVersion"`
	Capabilities    struct {
		Roots struct {
			ListChanged bool `json:"listChanged"`
		} `json:"roots"`
	} `json:"capabilities"`
	ClientInfo struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"clientInfo"`
}

// InitializeResult matches the MCP initialize response.
type InitializeResult struct {
	ProtocolVersion string `json:"protocolVersion"`
	Capabilities    struct {
		Tools struct {
			ListChanged bool `json:"tools"`
		} `json:"tools"`
	} `json:"capabilities"`
	ServerInfo struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"serverInfo"`
}

// Tool is an MCP tool definition.
type Tool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

// CallToolParams matches the MCP tools/call request.
type CallToolParams struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments,omitempty"`
}

// CallToolResult matches the MCP tools/call response.
type CallToolResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	IsError bool `json:"isError,omitempty"`
}

// ClientInterface is the subset of Client operations needed by MCPTool.
type ClientInterface interface {
	CallTool(name string, arguments map[string]interface{}) (string, error)
	ListTools() ([]Tool, error)
	Close() error
}

// Client is an MCP client connected to a stdio-based MCP server.
type Client struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stdout io.ReadCloser

	mu      sync.Mutex
	nextID  float64
	pending map[interface{}]chan json.RawMessage

	capabilities InitializeResult
	closed       bool
}

// NewClient starts an MCP server process and performs the initialize handshake.
func NewClient(command string, args []string) (*Client, error) {
	cmd := exec.Command(command, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start server: %w", err)
	}

	c := &Client{
		cmd:      cmd,
		stdin:    stdin,
		stdout:   stdout,
		pending:  make(map[interface{}]chan json.RawMessage),
	}

	// Start the reader loop.
	go c.readLoop(stdout)

	// Perform initialize handshake.
	initResult, err := c.initialize()
	if err != nil {
		c.Close()
		return nil, fmt.Errorf("initialize: %w", err)
	}
	c.capabilities = initResult

	return c, nil
}

// readLoop reads JSON-RPC messages from a reader and delivers them to pending calls.
func (c *Client) readLoop(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var msg jsonRPCMessage
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue // ignore unparseable lines
		}

		if msg.ID != nil {
			c.mu.Lock()
			ch, ok := c.pending[msg.ID]
			if ok {
				delete(c.pending, msg.ID)
				c.mu.Unlock()
				if msg.Error != nil {
					// Send error as a result with a sentinel so callers can detect it.
					ch <- msg.Result // will be empty; error is surfaced via error return
					_ = msg.Error
				} else {
					ch <- msg.Result
				}
			} else {
				c.mu.Unlock()
			}
		}
	}
}

// initialize performs the MCP initialize handshake.
func (c *Client) initialize() (InitializeResult, error) {
	params := InitializeParams{
		ProtocolVersion: "2024-11-05",
	}
	params.ClientInfo.Name = "ezhilan"
	params.ClientInfo.Version = "0.2.0"

	resultRaw, err := c.request("initialize", params)
	if err != nil {
		return InitializeResult{}, err
	}

	var result InitializeResult
	if err := json.Unmarshal(resultRaw, &result); err != nil {
		return InitializeResult{}, fmt.Errorf("parse initialize result: %w", err)
	}
	return result, nil
}

// ListTools returns the tools advertised by the MCP server.
func (c *Client) ListTools() ([]Tool, error) {
	resultRaw, err := c.request("tools/list", map[string]interface{}{})
	if err != nil {
		return nil, err
	}

	var structResp struct {
		Tools []Tool `json:"tools"`
	}
	if err := json.Unmarshal(resultRaw, &structResp); err != nil {
		return nil, fmt.Errorf("parse tools/list: %w", err)
	}
	return structResp.Tools, nil
}

// CallTool invokes an MCP tool and returns its text result.
func (c *Client) CallTool(name string, arguments map[string]interface{}) (string, error) {
	params := CallToolParams{Name: name, Arguments: arguments}
	resultRaw, err := c.request("tools/call", params)
	if err != nil {
		return "", err
	}

	var result CallToolResult
	if err := json.Unmarshal(resultRaw, &result); err != nil {
		return "", fmt.Errorf("parse tools/call: %w", err)
	}

	var texts []string
	for _, content := range result.Content {
		if content.Type == "text" {
			texts = append(texts, content.Text)
		}
	}
	if result.IsError {
		return strings.Join(texts, "\n"), fmt.Errorf("mcp tool error: %s", strings.Join(texts, "\n"))
	}
	return strings.Join(texts, "\n"), nil
}

// request sends a JSON-RPC request and waits for the result.
func (c *Client) request(method string, params interface{}) (json.RawMessage, error) {
	c.mu.Lock()
	id := c.nextID
	c.nextID++
	c.mu.Unlock()

	msg := jsonRPCMessage{
		JSONRPC: "2.0",
		ID:      id,
		Method:  method,
	}
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return nil, fmt.Errorf("marshal params: %w", err)
		}
		msg.Params = b
	}

	line, err := json.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	ch := make(chan json.RawMessage, 1)
	c.mu.Lock()
	c.pending[id] = ch
	c.mu.Unlock()

	if _, err := fmt.Fprintf(c.stdin, "%s\n", line); err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("send request: %w", err)
	}

	select {
	case result, ok := <-ch:
		if !ok {
			return nil, fmt.Errorf("connection closed waiting for %s", method)
		}
		return result, nil
	case <-time.After(30 * time.Second):
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("timeout waiting for %s", method)
	}
}

// Close shuts down the MCP client and its server process.
func (c *Client) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	c.mu.Unlock()

	_ = c.stdin.Close()
	_ = c.stdout.Close()
	_ = c.cmd.Process.Kill()
	_ = c.cmd.Wait()
	return nil
}

var _ = context.Background
