package mcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"
)

// mockSSEServer is a minimal HTTP+SSE MCP server for testing.
type mockSSEServer struct {
	server   *http.Server
	url      string
	conns    map[string]chan string
	connsMu  sync.Mutex
	handler  func(method string, params map[string]interface{}) (interface{}, error)
}

func newMockSSEServer(t *testing.T, handler func(method string, params map[string]interface{}) (interface{}, error)) *mockSSEServer {
	t.Helper()
	m := &mockSSEServer{
		conns:   make(map[string]chan string),
		handler: handler,
	}

	mux := http.NewServeMux()

	mux.HandleFunc("/sse", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")
		flusher, _ := w.(http.Flusher)

		sessionID := fmt.Sprintf("sess-%d", time.Now().UnixNano())
		ch := make(chan string, 10)
		m.connsMu.Lock()
		m.conns[sessionID] = ch
		m.connsMu.Unlock()

		fmt.Fprintf(w, "event: endpoint\ndata: /message?session=%s\n\n", sessionID)
		flusher.Flush()

		for msg := range ch {
			fmt.Fprintf(w, "data: %s\n\n", msg)
			flusher.Flush()
		}
	})

	mux.HandleFunc("/message", func(w http.ResponseWriter, r *http.Request) {
		sessionID := r.URL.Query().Get("session")
		m.connsMu.Lock()
		ch, ok := m.conns[sessionID]
		m.connsMu.Unlock()
		if !ok {
			http.Error(w, "unknown session", http.StatusBadRequest)
			return
		}

		body, _ := io.ReadAll(r.Body)
		var msg jsonRPCMessage
		if err := json.Unmarshal(body, &msg); err != nil {
			http.Error(w, "invalid JSON", http.StatusBadRequest)
			return
		}

		paramsMap := map[string]interface{}{}
		if len(msg.Params) > 0 {
			json.Unmarshal(msg.Params, &paramsMap)
		}

		var result interface{}
		var err error
		if msg.Method == "initialize" {
			result = map[string]interface{}{
				"protocolVersion": "2024-11-05",
				"serverInfo":      map[string]string{"name": "mock", "version": "0.1.0"},
			}
		} else if msg.Method == "tools/list" {
			result = map[string]interface{}{
				"tools": []map[string]interface{}{
					{
						"name":        "echo",
						"description": "Echoes back",
						"inputSchema": map[string]interface{}{
							"type":       "object",
							"properties": map[string]interface{}{"message": map[string]interface{}{"type": "string"}},
							"required":   []interface{}{"message"},
						},
					},
				},
			}
		} else if msg.Method == "tools/call" {
			name, _ := paramsMap["name"].(string)
			arguments, _ := paramsMap["arguments"].(map[string]interface{})
			if name == "echo" {
				result = map[string]interface{}{
					"content": []map[string]interface{}{
						{"type": "text", "text": arguments["message"]},
					},
				}
			}
		}

		if m.handler != nil {
			hResult, hErr := m.handler(msg.Method, paramsMap)
			if hErr != nil {
				err = hErr
			} else {
				result = hResult
			}
		}

		var response map[string]interface{}
		if err != nil {
			response = map[string]interface{}{
				"jsonrpc": "2.0",
				"id":      msg.ID,
				"error":   map[string]interface{}{"code": -32603, "message": err.Error()},
			}
		} else {
			response = map[string]interface{}{
				"jsonrpc": "2.0",
				"id":      msg.ID,
				"result":  result,
			}
		}
		responseBytes, _ := json.Marshal(response)
		ch <- string(responseBytes)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("{}"))
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	m.server = &http.Server{Handler: mux}
	go m.server.Serve(ln)
	m.url = "http://" + ln.Addr().String() + "/sse"

	t.Cleanup(func() {
		m.server.Close()
	})
	return m
}

func TestHTTPClientEndToEnd(t *testing.T) {
	srv := newMockSSEServer(t, nil)

	client, err := NewHTTPClient(srv.url)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	defer client.Close()

	tools, err := client.ListTools()
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	if len(tools) != 1 || tools[0].Name != "echo" {
		t.Fatalf("unexpected tools: %+v", tools)
	}

	result, err := client.CallTool("echo", map[string]interface{}{"message": "hello http mcp"})
	if err != nil {
		t.Fatalf("call tool: %v", err)
	}
	if result != "hello http mcp" {
		t.Fatalf("expected 'hello http mcp', got %q", result)
	}

	t.Log("PASS: HTTP MCP client end-to-end works")
}