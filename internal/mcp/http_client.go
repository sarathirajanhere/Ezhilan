package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// HTTPClient is an MCP client that connects to a remote MCP server over
// HTTP + Server-Sent Events (SSE).
type HTTPClient struct {
	baseURL   string
	endpoint  string
	http      *http.Client // for SSE (no timeout)
	postHTTP  *http.Client // for POST requests (30s timeout)

	mu      sync.Mutex
	nextID  float64
	pending map[float64]chan json.RawMessage

	sseScan   *bufio.Reader
	sseClose  func() error
	closed    chan struct{}
	once      sync.Once
	dispatcherStarted bool
}

// NewHTTPClient connects to an MCP server over HTTP+SSE.
// baseURL should be the SSE endpoint, e.g. "http://localhost:8080/sse".
func NewHTTPClient(baseURL string) (*HTTPClient, error) {
	if !strings.HasPrefix(baseURL, "http://") && !strings.HasPrefix(baseURL, "https://") {
		return nil, fmt.Errorf("invalid base URL: %s", baseURL)
	}

	c := &HTTPClient{
		baseURL: strings.TrimSuffix(baseURL, "/"),
		http:    http.DefaultClient, // no timeout for SSE (stays open indefinitely)
		postHTTP: &http.Client{
			Timeout: 30 * time.Second,
		},
		pending: make(map[float64]chan json.RawMessage),
		closed:  make(chan struct{}),
	}

	// Open SSE stream, extract endpoint, keep connection open for dispatch.
	if err := c.connectSSE(); err != nil {
		return nil, fmt.Errorf("sse connect: %w", err)
	}

	// Start response dispatcher on the same SSE connection.
	go c.dispatchSSE()

	// Initialize handshake.
	if _, err := c.initialize(); err != nil {
		c.Close()
		return nil, fmt.Errorf("initialize: %w", err)
	}

	return c, nil
}

// connectSSE opens a single SSE connection, extracts the message endpoint,
// and keeps the connection open for response dispatch.
func (c *HTTPClient) connectSSE() error {
	req, err := http.NewRequest("GET", c.baseURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return fmt.Errorf("SSE endpoint returned %s", resp.Status)
	}

	scan := bufio.NewReader(resp.Body)

	// Read events until we find the endpoint.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		event, data, err := readSSEEvent(scan)
		if err != nil {
			if err == io.EOF {
				resp.Body.Close()
				return fmt.Errorf("SSE stream closed before endpoint")
			}
			continue
		}
		if event == "endpoint" {
			endpoint := strings.TrimSpace(data)
			if endpoint == "" {
				continue
			}
			if !strings.HasPrefix(endpoint, "http") {
				base, err := url.Parse(c.baseURL)
				if err != nil {
					resp.Body.Close()
					return err
				}
				ref, err := url.Parse(endpoint)
				if err != nil {
					resp.Body.Close()
					return err
				}
				endpoint = base.ResolveReference(ref).String()
			}
			c.endpoint = endpoint
			// Keep this connection open for dispatch.
			c.sseScan = scan
			c.sseClose = func() error { return resp.Body.Close() }
			return nil
		}
	}
	resp.Body.Close()
	return fmt.Errorf("timeout waiting for SSE endpoint")
}

// dispatchSSE reads SSE events on the persistent connection and dispatches
// JSON-RPC responses to pending request channels.
func (c *HTTPClient) dispatchSSE() {
	for {
		select {
		case <-c.closed:
			return
		default:
		}

		if c.sseScan == nil {
			time.Sleep(10 * time.Millisecond)
			continue
		}

		event, data, err := readSSEEvent(c.sseScan)
		if err != nil {
			if err == io.EOF {
				return
			}
			continue
		}
		if event != "" && event != "endpoint" {
			continue
		}

		trimmed := strings.TrimSpace(data)
		if trimmed == "" {
			continue
		}
		var msg jsonRPCMessage
		if err := json.Unmarshal([]byte(trimmed), &msg); err != nil {
			continue
		}
		if msg.ID == nil {
			continue
		}

		id, ok := msg.ID.(float64)
		if !ok {
			continue
		}

		c.mu.Lock()
		ch, exists := c.pending[id]
		if exists {
			delete(c.pending, id)
		}
		c.mu.Unlock()

		if exists {
			if msg.Error != nil {
				ch <- nil
			} else {
				ch <- msg.Result
			}
		}
	}
}

// initialize performs the MCP initialize handshake over HTTP.
func (c *HTTPClient) initialize() (InitializeResult, error) {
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
func (c *HTTPClient) ListTools() ([]Tool, error) {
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
func (c *HTTPClient) CallTool(name string, arguments map[string]interface{}) (string, error) {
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

// request sends a JSON-RPC request via POST and waits for the result on the SSE stream.
func (c *HTTPClient) request(method string, params interface{}) (json.RawMessage, error) {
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

	c.mu.Lock()
	endpoint := c.endpoint
	c.mu.Unlock()
	if endpoint == "" {
		return nil, fmt.Errorf("no SSE endpoint available")
	}

	ch := make(chan json.RawMessage, 1)
	c.mu.Lock()
	c.pending[id] = ch
	c.mu.Unlock()

	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(line))
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.postHTTP.Do(req)
	if err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("send request: %w", err)
	}
	resp.Body.Close()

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
	case <-c.closed:
		return nil, fmt.Errorf("client closed")
	}
}

// Close shuts down the HTTP client and SSE connection.
func (c *HTTPClient) Close() error {
	c.once.Do(func() {
		close(c.closed)
	})
	if c.sseClose != nil {
		_ = c.sseClose()
	}
	return nil
}

// Compile-time interface check.
var _ ClientInterface = (*HTTPClient)(nil)

// readSSEEvent reads a single SSE event (event + data lines).
func readSSEEvent(scan *bufio.Reader) (string, string, error) {
	var event, data string
	for {
		line, err := scan.ReadString('\n')
		if err != nil {
			return "", "", err
		}
		line = strings.TrimRight(line, "\r\n")

		if line == "" {
			if event != "" || data != "" {
				return event, data, nil
			}
			continue
		}

		if strings.HasPrefix(line, "event:") {
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		} else if strings.HasPrefix(line, "data:") {
			data += strings.TrimPrefix(line, "data:") + "\n"
		}
	}
}
