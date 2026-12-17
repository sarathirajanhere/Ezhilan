// Package client implements the Ezhilan Team Sync client: a WebSocket client
// that connects an Ezhilan instance to the team coordination server.
//
// The client handles presence heartbeats, file-intent announcements, and
// event replay after reconnect. All messages from the server are treated as
// information only — never auto-executed on the local machine.
package client

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Presence mirrors the server's presence model.
type Presence struct {
	MemberID      string    `json:"member_id"`
	ProjectID     string    `json:"project_id"`
	Online        bool      `json:"online"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
	CurrentTask   string    `json:"current_task,omitempty"`
	EditingFile   string    `json:"editing_file,omitempty"`
}

// FileIntent mirrors the server's file intent model.
type FileIntent struct {
	MemberID  string    `json:"member_id"`
	FilePath  string    `json:"file_path"`
	Intent    string    `json:"intent"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Decision mirrors the server's decision model.
type Decision struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"project_id"`
	Content   string    `json:"content"`
	AuthorID  string    `json:"author_id"`
	CreatedAt time.Time `json:"created_at"`
}

// Handoff mirrors the server's handoff model.
type Handoff struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	TaskID      string    `json:"task_id"`
	FromID      string    `json:"from_id"`
	ToID        string    `json:"to_id"`
	Content     string    `json:"content"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	AcceptedAt  time.Time `json:"accepted_at,omitempty"`
}

// InterfaceAnnounce mirrors an interface change announcement.
type InterfaceAnnounce struct {
	MemberID string `json:"member_id"`
	Summary  string `json:"summary"`
	Details  string `json:"details"`
}

// PendingOp mirrors the server's pending operation model.
type PendingOp struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"project_id"`
	MemberID      string    `json:"member_id"`
	OpType        string    `json:"op_type"`
	OpPayload     string    `json:"op_payload"`
	BaseRevision  string    `json:"base_revision"`
	IdempotencyKey string   `json:"idempotency_key"`
	Status        string    `json:"status"`
	CreatedAt     time.Time `json:"created_at"`
	ProcessedAt   time.Time `json:"processed_at,omitempty"`
}

// Event is a generic server event.
type Event struct {
	ID         string      `json:"id"`
	ProjectID  string      `json:"project_id"`
	Sequence   int         `json:"sequence"`
	EventType  string      `json:"event_type"`
	ActorID    string      `json:"actor_id"`
	EntityType string      `json:"entity_type"`
	EntityID   string      `json:"entity_id"`
	Payload    interface{} `json:"payload,omitempty"`
	CreatedAt  time.Time   `json:"created_at"`
}

// Config holds client configuration.
type Config struct {
	ServerURL   string        // WebSocket URL, e.g. ws://localhost:8765/ws
	ProjectID   string
	MemberID    string
	MemberName  string
	HeartbeatInterval time.Duration
}

// Client connects an Ezhilan instance to the team server.
type Client struct {
	conn      *websocket.Conn
	httpURL   string // base HTTP URL derived from WebSocket URL
	mu        sync.Mutex
	projectID string
	memberID  string
	memberName string

	// Local pending ops queue for offline-first sync.
	// Ops are queued here when the client is offline and auto-submitted on reconnect.
	pendingOps map[string]*PendingOp

	// Event handlers (set by the caller).
	OnPresenceUpdate    func([]Presence)
	OnFileIntent        func(FileIntent)
	OnDecisionCreated   func(Decision)
	OnTaskClaimed       func(string, string) // taskID, memberID
	OnTaskReleased      func(string, string) // taskID, memberID
	OnHandoffCreated    func(Handoff)
	OnInterfaceAnnounce func(InterfaceAnnounce)
	OnEvent             func(Event)           // catch-all for any event

	connected bool
	done      chan struct{}
}

// New creates a client but does not connect yet.
func New(cfg Config) *Client {
	if cfg.HeartbeatInterval == 0 {
		cfg.HeartbeatInterval = 5 * time.Second
	}
	httpURL := cfg.ServerURL
	// Derive HTTP base URL from WebSocket URL: ws://host:port/ws -> http://host:port
	if strings.HasPrefix(httpURL, "ws://") {
		httpURL = "http://" + strings.TrimPrefix(httpURL, "ws://")
	} else if strings.HasPrefix(httpURL, "wss://") {
		httpURL = "https://" + strings.TrimPrefix(httpURL, "wss://")
	}
	// Strip the /ws path if present
	httpURL = strings.TrimSuffix(httpURL, "/ws")
	return &Client{
		httpURL:     httpURL,
		projectID:   cfg.ProjectID,
		memberID:    cfg.MemberID,
		memberName:  cfg.MemberName,
		done:        make(chan struct{}),
		pendingOps:  make(map[string]*PendingOp),
	}
}

// Connect dials the server, registers the client, and starts the read loop.
// lastSeq is the last event sequence the client has processed (0 for none).
func (c *Client) Connect(serverURL string, lastSeq int) error {
	u, err := url.Parse(serverURL)
	if err != nil {
		return fmt.Errorf("parse server url: %w", err)
	}
	q := u.Query()
	q.Set("project_id", c.projectID)
	q.Set("member_id", c.memberID)
	u.RawQuery = q.Encode()

	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, resp, err := dialer.Dial(u.String(), nil)
	if err != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return fmt.Errorf("websocket dial: %w", err)
	}
	c.conn = conn
	c.connected = true
	log.Printf("team client: connected to %s (project=%s, member=%s)", serverURL, c.projectID, c.memberID)

	// Replay missed events from the durable event log.
	if lastSeq > 0 {
		go c.replayEvents(lastSeq)
	}

	// Auto-submit any locally queued pending operations on reconnect.
	go c.flushPendingOps()

	go c.readLoop()
	go c.heartbeatLoop()

	return nil
}

// replayEvents fetches events since lastSeq from the REST API and dispatches
// them to the appropriate handlers. Runs in a goroutine so it doesn't block
// the WebSocket connection.
func (c *Client) replayEvents(lastSeq int) {
	resp, err := http.Get(c.httpURL + "/api/v1/projects/" + c.projectID + "/events?since=" + fmt.Sprintf("%d", lastSeq))
	if err != nil {
		log.Printf("team client: replay events: %v", err)
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("team client: replay read: %v", err)
		return
	}
	if resp.StatusCode >= 400 {
		log.Printf("team client: replay: %s", string(body))
		return
	}
	var events []Event
	if err := json.Unmarshal(body, &events); err != nil {
		log.Printf("team client: replay unmarshal: %v", err)
		return
	}
	for _, e := range events {
		c.dispatchEvent(e)
	}
}

// dispatchEvent routes a replayed event to the appropriate handler.
func (c *Client) dispatchEvent(e Event) {
	switch e.EventType {
	case "presence_update":
		if c.OnPresenceUpdate != nil {
			// Presence snapshot is dispatched via WebSocket; replay is informational.
		}
	case "file_intent":
		if c.OnFileIntent != nil {
			var fi FileIntent
			if b, _ := json.Marshal(e.Payload); json.Unmarshal(b, &fi) == nil {
				c.OnFileIntent(fi)
			}
		}
	case "decision_created":
		if c.OnDecisionCreated != nil {
			var dec Decision
			if b, _ := json.Marshal(e.Payload); json.Unmarshal(b, &dec) == nil {
				c.OnDecisionCreated(dec)
			}
		}
	case "task_claimed":
		if c.OnTaskClaimed != nil {
			var payload struct {
				TaskID   string `json:"task_id"`
				MemberID string `json:"member_id"`
			}
			if b, _ := json.Marshal(e.Payload); json.Unmarshal(b, &payload) == nil {
				c.OnTaskClaimed(payload.TaskID, payload.MemberID)
			}
		}
	case "task_released":
		if c.OnTaskReleased != nil {
			var payload struct {
				TaskID   string `json:"task_id"`
				MemberID string `json:"member_id"`
			}
			if b, _ := json.Marshal(e.Payload); json.Unmarshal(b, &payload) == nil {
				c.OnTaskReleased(payload.TaskID, payload.MemberID)
			}
		}
	case "handoff_created":
		if c.OnHandoffCreated != nil {
			var h Handoff
			if b, _ := json.Marshal(e.Payload); json.Unmarshal(b, &h) == nil {
				c.OnHandoffCreated(h)
			}
		}
	case "interface_announce":
		if c.OnInterfaceAnnounce != nil {
			var announce InterfaceAnnounce
			if b, _ := json.Marshal(e.Payload); json.Unmarshal(b, &announce) == nil {
				c.OnInterfaceAnnounce(announce)
			}
		}
	case "worktree_created":
		// Worktree events are informational; log them.
		log.Printf("team client: replay: worktree %s created on branch %s", e.EntityID, e.EntityType)
	}
}

// Close disconnects from the server and marks the member offline.
func (c *Client) Close() error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return nil
	}
	c.connected = false
	c.mu.Unlock()
	close(c.done)
	return c.conn.Close()
}

// SendPresence sends a presence heartbeat with current task and editing file.
func (c *Client) SendPresence(currentTask, editingFile string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("not connected")
	}
	c.mu.Unlock()

	msg := map[string]interface{}{
		"type":           "heartbeat",
		"current_task":   currentTask,
		"editing_file":   editingFile,
	}
	return c.sendJSON(msg)
}

// SendFileIntent announces that this member is editing a file.
func (c *Client) SendFileIntent(filePath, intent string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("not connected")
	}
	c.mu.Unlock()

	msg := map[string]interface{}{
		"type":     "file_intent",
		"member_id": c.memberID,
		"file_path": filePath,
		"intent":    intent,
	}
	return c.sendJSON(msg)
}

// ClearFileIntent removes this member's intent on a file.
func (c *Client) ClearFileIntent(filePath string) error {
	return c.SendFileIntent(filePath, "done")
}

// SendDecision creates a shared decision on the server.
func (c *Client) SendDecision(content string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("not connected")
	}
	c.mu.Unlock()

	msg := map[string]interface{}{
		"type":      "decision",
		"content":   content,
		"author_id": c.memberID,
	}
	return c.sendJSON(msg)
}

// CreateHandoff creates a task handoff via HTTP REST API.
func (c *Client) CreateHandoff(taskID, toID, content string) (*Handoff, error) {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return nil, fmt.Errorf("not connected")
	}
	c.mu.Unlock()

	req := map[string]string{
		"task_id": taskID,
		"from_id": c.memberID,
		"to_id":   toID,
		"content": content,
	}
	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal: %w", err)
	}
	resp, err := http.Post(c.httpURL+"/api/v1/projects/"+c.projectID+"/handoffs", "application/json", strings.NewReader(string(data)))
	if err != nil {
		return nil, fmt.Errorf("post handoff: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("create handoff: %s", string(body))
	}
	var h Handoff
	if err := json.Unmarshal(body, &h); err != nil {
		return nil, fmt.Errorf("unmarshal handoff: %w", err)
	}
	return &h, nil
}

// AcceptHandoff accepts a pending handoff via HTTP REST API.
func (c *Client) AcceptHandoff(handoffID string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("not connected")
	}
	c.mu.Unlock()

	req := map[string]string{"to_id": c.memberID}
	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	resp, err := http.Post(c.httpURL+"/api/v1/handoffs/"+handoffID+"/accept", "application/json", strings.NewReader(string(data)))
	if err != nil {
		return fmt.Errorf("post accept: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("accept handoff: %s", string(body))
	}
	return nil
}

// GetHandoffs fetches all handoffs for the project via HTTP REST API.
func (c *Client) GetHandoffs() ([]*Handoff, error) {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return nil, fmt.Errorf("not connected")
	}
	c.mu.Unlock()

	resp, err := http.Get(c.httpURL + "/api/v1/projects/" + c.projectID + "/handoffs")
	if err != nil {
		return nil, fmt.Errorf("get handoffs: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("get handoffs: %s", string(body))
	}
	var handoffs []*Handoff
	if err := json.Unmarshal(body, &handoffs); err != nil {
		return nil, fmt.Errorf("unmarshal handoffs: %w", err)
	}
	return handoffs, nil
}

// GetDecisionsContext fetches all decisions for the project, formatted for
// injection into the agent's context window.
func (c *Client) GetDecisionsContext() ([]*Decision, error) {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return nil, fmt.Errorf("not connected")
	}
	c.mu.Unlock()

	resp, err := http.Get(c.httpURL + "/api/v1/projects/" + c.projectID + "/decisions")
	if err != nil {
		return nil, fmt.Errorf("get decisions: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("get decisions: %s", string(body))
	}
	var decisions []*Decision
	if err := json.Unmarshal(body, &decisions); err != nil {
		return nil, fmt.Errorf("unmarshal decisions: %w", err)
	}
	return decisions, nil
}

// InterfaceAnnounce broadcasts an interface change via HTTP REST API.
func (c *Client) InterfaceAnnounce(summary, details string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("not connected")
	}
	c.mu.Unlock()

	req := map[string]string{
		"member_id": c.memberID,
		"summary":   summary,
		"details":   details,
	}
	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	resp, err := http.Post(c.httpURL+"/api/v1/projects/"+c.projectID+"/interface-announce", "application/json", strings.NewReader(string(data)))
	if err != nil {
		return fmt.Errorf("post interface announce: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("interface announce: %s", string(body))
	}
	return nil
}

func (c *Client) sendJSON(v interface{}) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.connected {
		return fmt.Errorf("not connected")
	}
	return c.conn.WriteMessage(websocket.TextMessage, data)
}

// readLoop reads messages from the server and dispatches to handlers.
func (c *Client) readLoop() {
	defer func() {
		c.mu.Lock()
		c.connected = false
		c.mu.Unlock()
	}()
	for {
		select {
		case <-c.done:
			return
		default:
		}
		var msg struct {
			Type      string          `json:"type"`
			Payload   json.RawMessage `json:"payload"`
			CreatedAt time.Time       `json:"created_at"`
		}
		if err := c.conn.ReadJSON(&msg); err != nil {
			log.Printf("team client: read: %v", err)
			return
		}
		switch msg.Type {
		case "presence_snapshot":
			var presences []Presence
			if err := json.Unmarshal(msg.Payload, &presences); err != nil {
				log.Printf("team client: unmarshal presence_snapshot: %v", err)
				continue
			}
			if c.OnPresenceUpdate != nil {
				c.OnPresenceUpdate(presences)
			}

		case "presence_update":
			var presences []Presence
			if err := json.Unmarshal(msg.Payload, &presences); err != nil {
				log.Printf("team client: unmarshal presence_update: %v", err)
				continue
			}
			if c.OnPresenceUpdate != nil {
				c.OnPresenceUpdate(presences)
			}

		case "file_intent":
			var fi FileIntent
			if err := json.Unmarshal(msg.Payload, &fi); err != nil {
				log.Printf("team client: unmarshal file_intent: %v", err)
				continue
			}
			if c.OnFileIntent != nil {
				c.OnFileIntent(fi)
			}

		case "decision_created":
			var dec Decision
			if err := json.Unmarshal(msg.Payload, &dec); err != nil {
				log.Printf("team client: unmarshal decision_created: %v", err)
				continue
			}
			if c.OnDecisionCreated != nil {
				c.OnDecisionCreated(dec)
			}

		case "task_claimed":
			var payload struct {
				TaskID   string `json:"task_id"`
				MemberID string `json:"member_id"`
			}
			if err := json.Unmarshal(msg.Payload, &payload); err != nil {
				log.Printf("team client: unmarshal task_claimed: %v", err)
				continue
			}
			if c.OnTaskClaimed != nil {
				c.OnTaskClaimed(payload.TaskID, payload.MemberID)
			}

		case "task_released":
			var payload struct {
				TaskID   string `json:"task_id"`
				MemberID string `json:"member_id"`
			}
			if err := json.Unmarshal(msg.Payload, &payload); err != nil {
				log.Printf("team client: unmarshal task_released: %v", err)
				continue
			}
			if c.OnTaskReleased != nil {
				c.OnTaskReleased(payload.TaskID, payload.MemberID)
			}

		case "handoff_created":
			var h Handoff
			if err := json.Unmarshal(msg.Payload, &h); err != nil {
				log.Printf("team client: unmarshal handoff_created: %v", err)
				continue
			}
			if c.OnHandoffCreated != nil {
				c.OnHandoffCreated(h)
			}

		case "interface_announce":
			var announce InterfaceAnnounce
			if err := json.Unmarshal(msg.Payload, &announce); err != nil {
				log.Printf("team client: unmarshal interface_announce: %v", err)
				continue
			}
			if c.OnInterfaceAnnounce != nil {
				c.OnInterfaceAnnounce(announce)
			}
		}
	}
}

// heartbeatLoop sends periodic presence heartbeats to the server.
func (c *Client) heartbeatLoop() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-c.done:
			return
		case <-ticker.C:
			if err := c.SendPresence("", ""); err != nil {
				log.Printf("team client: heartbeat: %v", err)
				return
			}
		}
	}
}

// IsConnected returns true if the client is currently connected.
func (c *Client) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connected
}

// SubmitPendingOp queues an offline operation on the server for later sync.
func (c *Client) SubmitPendingOp(opType, opPayload, baseRevision, idempotencyKey string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("not connected")
	}
	c.mu.Unlock()

	req := map[string]string{
		"member_id":      c.memberID,
		"op_type":        opType,
		"op_payload":     opPayload,
		"base_revision":  baseRevision,
		"idempotency_key": idempotencyKey,
	}
	data, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}
	resp, err := http.Post(c.httpURL+"/api/v1/projects/"+c.projectID+"/pending-ops", "application/json", strings.NewReader(string(data)))
	if err != nil {
		return fmt.Errorf("post pending op: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("submit pending op: %s", string(body))
	}
	return nil
}

// QueuePendingOp queues a pending operation locally for auto-submit on reconnect.
// If the client is currently connected, it submits immediately to the server.
// Otherwise it's stored locally and flushed on the next Connect.
func (c *Client) QueuePendingOp(opType, opPayload, baseRevision, idempotencyKey string) error {
	c.mu.Lock()
	if c.connected {
		c.mu.Unlock()
		return c.SubmitPendingOp(opType, opPayload, baseRevision, idempotencyKey)
	}
	c.pendingOps[idempotencyKey] = &PendingOp{
		ID:            generateID("pop-"),
		ProjectID:     c.projectID,
		MemberID:      c.memberID,
		OpType:        opType,
		OpPayload:     opPayload,
		BaseRevision:  baseRevision,
		IdempotencyKey: idempotencyKey,
		Status:        "pending",
		CreatedAt:     time.Now(),
	}
	c.mu.Unlock()
	log.Printf("team client: queued pending op %s (type=%s, offline)", idempotencyKey, opType)
	return nil
}

// flushPendingOps submits all locally queued pending operations to the server.
func (c *Client) flushPendingOps() {
	c.mu.Lock()
	ops := make([]*PendingOp, 0, len(c.pendingOps))
	for _, op := range c.pendingOps {
		ops = append(ops, op)
	}
	c.mu.Unlock()

	for _, op := range ops {
		if err := c.SubmitPendingOp(op.OpType, op.OpPayload, op.BaseRevision, op.IdempotencyKey); err != nil {
			log.Printf("team client: flush pending op %s: %v (will retry on next connect)", op.IdempotencyKey, err)
			continue
		}
		c.mu.Lock()
		delete(c.pendingOps, op.IdempotencyKey)
		c.mu.Unlock()
		log.Printf("team client: flushed pending op %s (type=%s)", op.IdempotencyKey, op.OpType)
	}
}

// GetPendingOps fetches all pending operations for this member.
func (c *Client) GetPendingOps() ([]*PendingOp, error) {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return nil, fmt.Errorf("not connected")
	}
	c.mu.Unlock()

	resp, err := http.Get(c.httpURL + "/api/v1/projects/" + c.projectID + "/pending-ops?member_id=" + c.memberID)
	if err != nil {
		return nil, fmt.Errorf("get pending ops: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("get pending ops: %s", string(body))
	}
	var ops []*PendingOp
	if err := json.Unmarshal(body, &ops); err != nil {
		return nil, fmt.Errorf("unmarshal pending ops: %w", err)
	}
	return ops, nil
}

// MarkPendingOpProcessed tells the server a pending op has been applied locally.
func (c *Client) MarkPendingOpProcessed(opID string) error {
	c.mu.Lock()
	if !c.connected {
		c.mu.Unlock()
		return fmt.Errorf("not connected")
	}
	c.mu.Unlock()

	req, err := http.NewRequest(http.MethodDelete, c.httpURL+"/api/v1/projects/"+c.projectID+"/pending-ops/"+opID+"?member_id="+c.memberID, nil)
	if err != nil {
		return fmt.Errorf("create delete request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("delete pending op: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("mark pending op processed: %s", string(body))
	}
	return nil
}

var _ = log.Printf
var _ = time.Second
var _ = io.ReadAll

// generateID creates a simple prefixed ID.
func generateID(prefix string) string {
	return fmt.Sprintf("%s%d", prefix, time.Now().UnixNano())
}
