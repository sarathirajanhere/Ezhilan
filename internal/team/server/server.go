// Package server implements the Ezhilan Team Sync Server: an HTTP + WebSocket
// coordination server that lets multiple Ezhilan instances share presence,
// task claims, file intents, decisions, and events.
//
// Git remains the source of truth for code. The server is purely a
// coordination layer — it never executes code, never sees API keys, and
// never auto-applies changes to a member's worktree.
package server

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Server is the team coordination server.
type Server struct {
	store   *Store
	hub     *Hub
	addr    string
	apiKey  string // API key for authenticating requests (EZHILAN_TEAM_API_KEY env var)

	// upgrader upgrades HTTP connections to WebSocket.
	upgrader websocket.Upgrader
}

// NewServer creates a new server backed by the given store.
// apiKey, if non-empty, requires Authorization: Bearer <apiKey> on all mutating routes.
func NewStoreAndServer(dbPath, addr, apiKey string) (*Server, error) {
	store, err := NewStore(dbPath)
	if err != nil {
		return nil, err
	}
	// Restrict WebSocket origins to same-origin or localhost in production.
	// Allow all only when no API key is set (unauthenticated dev mode).
	checkOrigin := func(r *http.Request) bool {
		if apiKey == "" {
			return true // unauthenticated dev mode: allow all origins
		}
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true // no Origin header (e.g. curl, same-request)
		}
		// Allow localhost and same-origin
		return origin == "http://localhost:"+addr || origin == "http://127.0.0.1:"+addr ||
			origin == "https://localhost:"+addr || origin == "https://127.0.0.1:"+addr ||
			r.Host == extractHost(origin)
	}
	return &Server{
		store: store,
		hub:   NewHub(store),
		addr:  addr,
		apiKey: apiKey,
		upgrader: websocket.Upgrader{
			ReadBufferSize:  1024,
			WriteBufferSize: 1024,
			CheckOrigin:     checkOrigin,
		},
	}, nil
}

// extractHost returns the host portion of an Origin URL.
func extractHost(origin string) string {
	// Origin format: scheme://host[:port]
	rest := origin
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
	}
	if i := strings.Index(rest, "/"); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

// requireAPIKey returns middleware that checks the Authorization: Bearer <key> header.
func (s *Server) requireAPIKey(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.apiKey == "" {
			next(w, r)
			return
		}
		auth := r.Header.Get("Authorization")
		expected := "Bearer " + s.apiKey
		if auth != expected {
			http.Error(w, "unauthorized: invalid or missing API key", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

// Store returns the underlying store.
func (s *Server) Store() *Store {
	return s.store
}

// Hub returns the WebSocket hub.
func (s *Server) Hub() *Hub {
	return s.hub
}

// Start begins listening on the server address.
func (s *Server) Start() error {
	mux := http.NewServeMux()

	// REST API routes.
	mux.HandleFunc("GET /api/v1/projects", s.handleListProjects)
	mux.HandleFunc("POST /api/v1/projects", s.requireAPIKey(s.handleCreateProject))
	mux.HandleFunc("GET /api/v1/projects/{id}", s.handleGetProject)
	mux.HandleFunc("GET /api/v1/projects/{id}/events", s.handleListEvents)
	mux.HandleFunc("GET /api/v1/projects/{id}/members", s.handleListMembers)
	mux.HandleFunc("GET /api/v1/projects/{id}/presence", s.handlePresence)
	mux.HandleFunc("GET /api/v1/projects/{id}/tasks", s.handleListTasks)
	mux.HandleFunc("POST /api/v1/projects/{id}/tasks", s.requireAPIKey(s.handleCreateTask))
	mux.HandleFunc("POST /api/v1/projects/{id}/tasks/{taskID}/claim", s.requireAPIKey(s.handleClaimTask))
	mux.HandleFunc("GET /api/v1/projects/{id}/decisions", s.handleListDecisions)
	mux.HandleFunc("POST /api/v1/projects/{id}/decisions", s.requireAPIKey(s.handleCreateDecision))
	mux.HandleFunc("GET /api/v1/projects/{id}/file-intents", s.handleListFileIntents)
	mux.HandleFunc("POST /api/v1/projects/{id}/file-intents", s.requireAPIKey(s.handleSetFileIntent))
	mux.HandleFunc("DELETE /api/v1/projects/{id}/file-intents/{filePath}", s.requireAPIKey(s.handleClearFileIntent))
	mux.HandleFunc("GET /api/v1/projects/{id}/pending-ops", s.handleListPendingOps)
	mux.HandleFunc("POST /api/v1/projects/{id}/pending-ops", s.requireAPIKey(s.handleCreatePendingOp))
	mux.HandleFunc("DELETE /api/v1/projects/{id}/pending-ops/{opID}", s.requireAPIKey(s.handleDeletePendingOp))
	mux.HandleFunc("GET /api/v1/projects/{id}/worktrees", s.handleListWorktrees)
	mux.HandleFunc("POST /api/v1/projects/{id}/worktrees", s.requireAPIKey(s.handleCreateWorktree))
	mux.HandleFunc("GET /api/v1/projects/{id}/handoffs", s.handleListHandoffs)
	mux.HandleFunc("POST /api/v1/projects/{id}/handoffs", s.requireAPIKey(s.handleCreateHandoff))
	mux.HandleFunc("POST /api/v1/handoffs/{id}/accept", s.requireAPIKey(s.handleAcceptHandoff))
	mux.HandleFunc("POST /api/v1/projects/{id}/interface-announce", s.requireAPIKey(s.handleInterfaceAnnounce))
	mux.HandleFunc("GET /api/v1/invite/{code}/validate", s.handleValidateInvite)
	mux.HandleFunc("POST /api/v1/projects/{id}/invite", s.requireAPIKey(s.requireRole(s.handleCreateInvite, "lead")))
	mux.HandleFunc("GET /healthz", s.handleHealth)

	// WebSocket endpoint for real-time presence and events.
	mux.HandleFunc("/ws", s.handleWebSocket)

	log.Printf("team server listening on %s", s.addr)
	// Start background expiry monitor for stale presence and task claims.
	go s.startExpiryMonitor(30 * time.Second, 5 * time.Minute)
	return http.ListenAndServe(s.addr, mux)
}

// Shutdown stops the server and closes the store.
func (s *Server) Shutdown() error {
	s.hub.Close()
	return s.store.Close()
}

// startExpiryMonitor runs a background loop that checks for stale presence
// and releases task claims / clears file intents for offline members.
func (s *Server) startExpiryMonitor(checkInterval, staleThreshold time.Duration) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	for range ticker.C {
		stale, err := s.store.StalePresence(staleThreshold)
		if err != nil {
			log.Printf("team server: expiry monitor stale presence: %v", err)
			continue
		}
		for _, p := range stale {
			log.Printf("team server: member %s went stale (last heartbeat %s), releasing claims", p.MemberID, p.LastHeartbeat)
			// Mark offline.
			if err := s.store.SetOffline(p.MemberID); err != nil {
				log.Printf("team server: set offline %s: %v", p.MemberID, err)
				continue
			}
			// Release task claims.
			released, err := s.store.ReleaseTasksForMember(p.MemberID)
			if err != nil {
				log.Printf("team server: release tasks for %s: %v", p.MemberID, err)
			}
			// Clear file intents.
			if err := s.store.ClearFileIntentsForMember(p.MemberID); err != nil {
				log.Printf("team server: clear file intents for %s: %v", p.MemberID, err)
			}
			// Broadcast presence update + task releases.
			presences, _ := s.store.GetPresence(p.ProjectID)
			s.hub.broadcast <- ProjectEvent{
				ProjectID: p.ProjectID,
				Type:      "presence_update",
				Payload:   presences,
				CreatedAt: time.Now(),
			}
			for _, taskID := range released {
				s.hub.broadcast <- ProjectEvent{
					ProjectID: p.ProjectID,
					Type:      "task_released",
					Payload:   map[string]string{"task_id": taskID, "member_id": p.MemberID},
					CreatedAt: time.Now(),
				}
			}
		}
	}
}

// ---------- REST handlers ----------

func (s *Server) handleListProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := s.store.ListProjects()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

func (s *Server) handleCreateProject(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		OwnerID     string `json:"owner_id"`
		OwnerName   string `json:"owner_name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Name == "" || req.OwnerID == "" {
		http.Error(w, "name and owner_id are required", http.StatusBadRequest)
		return
	}
	p := &Project{
		ID:          generateID("proj-"),
		Name:        req.Name,
		Description: req.Description,
		OwnerID:     req.OwnerID,
		Status:      "active",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	if err := s.store.CreateProject(p); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Create a 24-hour invite code for the owner to share.
	ic, err := s.store.CreateInviteCode(p.ID, 24*time.Hour)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"project":   p,
		"invite_code": ic.Code,
		"expires_at": ic.ExpiresAt,
	})
}

func (s *Server) handleGetProject(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := s.store.GetProject(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleListMembers(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	members, err := s.store.GetMembers(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, members)
}

func (s *Server) handlePresence(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	presences, err := s.store.GetPresence(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, presences)
}

func (s *Server) handleListTasks(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	tasks, err := s.store.GetTasks(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
		OwnerID     string `json:"owner_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Title == "" {
		http.Error(w, "title is required", http.StatusBadRequest)
		return
	}
	t := &Task{
		ID:          generateID("task-"),
		ProjectID:   id,
		Title:       req.Title,
		Description: req.Description,
		Status:      "open",
		OwnerID:     req.OwnerID,
		CreatedAt:   time.Now(),
	}
	if err := s.store.CreateTask(t); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) handleClaimTask(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	taskID := r.PathValue("taskID")
	var req struct {
		MemberID string `json:"member_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.MemberID == "" {
		http.Error(w, "member_id is required", http.StatusBadRequest)
		return
	}
	if err := s.store.ClaimTask(taskID, req.MemberID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Broadcast via hub.
	s.hub.broadcast <- ProjectEvent{
		ProjectID: id,
		Type:      "task_claimed",
		Payload:   map[string]string{"task_id": taskID, "member_id": req.MemberID},
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "claimed"})
}

func (s *Server) handleListDecisions(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	decisions, err := s.store.GetDecisions(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, decisions)
}

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sinceStr := r.URL.Query().Get("since")
	since := 0
	if sinceStr != "" {
		fmt.Sscanf(sinceStr, "%d", &since)
	}
	events, err := s.store.GetEventsSince(id, since)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func (s *Server) handleCreateDecision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Content string `json:"content"`
		AuthorID string `json:"author_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.Content == "" || req.AuthorID == "" {
		http.Error(w, "content and author_id are required", http.StatusBadRequest)
		return
	}
	d := &Decision{
		ID:        generateID("dec-"),
		ProjectID: id,
		Content:   req.Content,
		AuthorID:  req.AuthorID,
		CreatedAt: time.Now(),
	}
	if err := s.store.CreateDecision(d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.hub.broadcast <- ProjectEvent{
		ProjectID: id,
		Type:      "decision_created",
		Payload:   d,
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *Server) handleListFileIntents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	intents, err := s.store.GetFileIntents(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, intents)
}

func (s *Server) handleSetFileIntent(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		MemberID string `json:"member_id"`
		FilePath string `json:"file_path"`
		Intent   string `json:"intent"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.MemberID == "" || req.FilePath == "" {
		http.Error(w, "member_id and file_path are required", http.StatusBadRequest)
		return
	}
	if req.Intent == "" {
		req.Intent = "edit"
	}
	if err := s.store.SetFileIntent(req.MemberID, id, req.FilePath, req.Intent); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.hub.broadcast <- ProjectEvent{
		ProjectID: id,
		Type:      "file_intent",
		Payload:   map[string]string{"member_id": req.MemberID, "file_path": req.FilePath, "intent": req.Intent},
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleClearFileIntent(w http.ResponseWriter, r *http.Request) {
	filePath := r.PathValue("filePath")
	// member_id from query param
	memberID := r.URL.Query().Get("member_id")
	if memberID == "" {
		http.Error(w, "member_id query param required", http.StatusBadRequest)
		return
	}
	if err := s.store.ClearFileIntent(memberID, filePath); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "cleared"})
}

func (s *Server) handleListWorktrees(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	worktrees, err := s.store.GetWorktrees(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, worktrees)
}

func (s *Server) handleCreateWorktree(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		TaskID       string `json:"task_id"`
		MemberID     string `json:"member_id"`
		Branch       string `json:"branch"`
		WorktreePath string `json:"worktree_path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.TaskID == "" || req.MemberID == "" || req.Branch == "" || req.WorktreePath == "" {
		http.Error(w, "task_id, member_id, branch, and worktree_path are required", http.StatusBadRequest)
		return
	}
	wt := &Worktree{
		ID:           generateID("wt-"),
		ProjectID:    id,
		TaskID:       req.TaskID,
		MemberID:     req.MemberID,
		Branch:       req.Branch,
		WorktreePath: req.WorktreePath,
		Status:       "active",
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}
	if err := s.store.CreateWorktree(wt); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.hub.broadcast <- ProjectEvent{
		ProjectID: id,
		Type:      "worktree_created",
		Payload:   wt,
		CreatedAt: time.Now(),
	}
	writeJSON(w, http.StatusCreated, wt)
}

func (s *Server) handleListPendingOps(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	memberID := r.URL.Query().Get("member_id")
	if memberID == "" {
		http.Error(w, "member_id query param required", http.StatusBadRequest)
		return
	}
	ops, err := s.store.GetPendingOps(memberID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Filter to this project only.
	var filtered []*PendingOp
	for _, op := range ops {
		if op.ProjectID == id {
			filtered = append(filtered, op)
		}
	}
	writeJSON(w, http.StatusOK, filtered)
}

func (s *Server) handleCreatePendingOp(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		MemberID      string `json:"member_id"`
		OpType        string `json:"op_type"`
		OpPayload     string `json:"op_payload"`
		BaseRevision  string `json:"base_revision"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.MemberID == "" || req.OpType == "" || req.IdempotencyKey == "" {
		http.Error(w, "member_id, op_type, and idempotency_key are required", http.StatusBadRequest)
		return
	}
	// Check idempotency - skip if already processed.
	exists, err := s.store.CheckPendingOpExists(req.IdempotencyKey)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if exists {
		writeJSON(w, http.StatusOK, map[string]string{"status": "duplicate"})
		return
	}
	op := &PendingOp{
		ID:             generateID("pop-"),
		ProjectID:      id,
		MemberID:       req.MemberID,
		OpType:         req.OpType,
		OpPayload:      req.OpPayload,
		BaseRevision:   req.BaseRevision,
		IdempotencyKey: req.IdempotencyKey,
		Status:         "pending",
		CreatedAt:      time.Now(),
	}
	if err := s.store.CreatePendingOp(op); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, op)
}

func (s *Server) handleDeletePendingOp(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	opID := r.PathValue("opID")
	memberID := r.URL.Query().Get("member_id")
	if memberID == "" {
		http.Error(w, "member_id query param required", http.StatusBadRequest)
		return
	}
	// Verify the op belongs to this member and project before deleting.
	ops, err := s.store.GetPendingOps(memberID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	found := false
	for _, op := range ops {
		if op.ID == opID && op.ProjectID == id {
			found = true
			break
		}
	}
	if !found {
		http.Error(w, "pending op not found", http.StatusNotFound)
		return
	}
	if err := s.store.MarkPendingOpProcessed(opID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "processed"})
}

func (s *Server) handleListHandoffs(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	handoffs, err := s.store.GetHandoffs(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, handoffs)
}

func (s *Server) handleCreateHandoff(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		TaskID   string `json:"task_id"`
		FromID   string `json:"from_id"`
		ToID     string `json:"to_id"`
		Content  string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.TaskID == "" || req.FromID == "" || req.ToID == "" || req.Content == "" {
		http.Error(w, "task_id, from_id, to_id, and content are required", http.StatusBadRequest)
		return
	}
	h := &Handoff{
		ID:        generateID("handoff-"),
		ProjectID: id,
		TaskID:    req.TaskID,
		FromID:    req.FromID,
		ToID:      req.ToID,
		Content:   req.Content,
		Status:    "pending",
		CreatedAt: time.Now(),
	}
	if err := s.store.CreateHandoff(h); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.hub.broadcast <- ProjectEvent{
		ProjectID: id,
		Type:      "handoff_created",
		Payload:   h,
		CreatedAt: time.Now(),
	}
	writeJSON(w, http.StatusCreated, h)
}

func (s *Server) handleAcceptHandoff(w http.ResponseWriter, r *http.Request) {
	handoffID := r.PathValue("id")
	var req struct {
		ToID string `json:"to_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.ToID == "" {
		http.Error(w, "to_id is required", http.StatusBadRequest)
		return
	}
	if err := s.store.AcceptHandoff(handoffID, req.ToID); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "accepted"})
}

func (s *Server) handleInterfaceAnnounce(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		MemberID string `json:"member_id"`
		Summary  string `json:"summary"`
		Details  string `json:"details"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if req.MemberID == "" || req.Summary == "" {
		http.Error(w, "member_id and summary are required", http.StatusBadRequest)
		return
	}
	announce := map[string]string{
		"member_id": req.MemberID,
		"summary":   req.Summary,
		"details":   req.Details,
	}
	s.hub.broadcast <- ProjectEvent{
		ProjectID: id,
		Type:      "interface_announce",
		Payload:   announce,
		CreatedAt: time.Now(),
	}
	// Also record as a decision for the shared context.
	d := &Decision{
		ID:        generateID("dec-"),
		ProjectID: id,
		Content:   fmt.Sprintf("Interface change: %s. %s", req.Summary, req.Details),
		AuthorID:  req.MemberID,
		CreatedAt: time.Now(),
	}
	if err := s.store.CreateDecision(d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "announced"})
}

func (s *Server) handleCreateInvite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	ic, err := s.store.CreateInviteCode(id, 24*time.Hour)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"invite_code": ic.Code,
		"expires_at":  ic.ExpiresAt,
	})
}

func (s *Server) handleValidateInvite(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if code == "" {
		http.Error(w, "invite code is required", http.StatusBadRequest)
		return
	}
	projectID, err := s.store.ValidateInviteCode(code)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"project_id": projectID,
		"code":       code,
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Health(); err != nil {
		http.Error(w, "unhealthy: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// ---------- WebSocket ----------

// Client represents a single WebSocket connection.
type Client struct {
	conn     *websocket.Conn
	hub      *Hub
	send     chan []byte
	projectID string
	memberID  string
}

// Hub manages WebSocket clients and broadcasts events.
type Hub struct {
	store     *Store
	clients   map[*Client]bool
	register  chan *Client
	unregister chan *Client
	broadcast chan ProjectEvent
	mu        sync.RWMutex
	closeOnce sync.Once
	closing   bool
}

// ProjectEvent is an event broadcast to all clients of a project.
type ProjectEvent struct {
	ProjectID string      `json:"project_id"`
	Type      string      `json:"type"`
	Payload   interface{} `json:"payload"`
	CreatedAt time.Time   `json:"created_at"`
}

// NewHub creates a new WebSocket hub and starts its run loop.
func NewHub(store *Store) *Hub {
	h := &Hub{
		store:      store,
		clients:    make(map[*Client]bool),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		broadcast:  make(chan ProjectEvent),
	}
	go h.run()
	return h
}

// run is the hub's main event loop.
func (h *Hub) run() {
	for {
		select {
		case client := <-h.register:
			h.clients[client] = true
			// Send initial presence snapshot.
			presences, _ := h.store.GetPresence(client.projectID)
			snapshot := ProjectEvent{
				ProjectID: client.projectID,
				Type:      "presence_snapshot",
				Payload:   presences,
				CreatedAt: time.Now(),
			}
			data, _ := json.Marshal(snapshot)
			select {
			case client.send <- data:
			default:
				close(client.send)
				delete(h.clients, client)
			}

		case client := <-h.unregister:
			h.mu.Lock()
			if _, ok := h.clients[client]; ok {
				delete(h.clients, client)
				close(client.send)
			}
			h.mu.Unlock()

		case event := <-h.broadcast:
			data, err := json.Marshal(event)
			if err != nil {
				log.Printf("team hub: marshal event: %v", err)
				continue
			}
			h.mu.RLock()
			for client := range h.clients {
				if client.projectID == event.ProjectID {
					select {
					case client.send <- data:
					default:
						close(client.send)
						delete(h.clients, client)
					}
				}
			}
			h.mu.RUnlock()
		}
	}
}

// Close shuts down the hub and all client connections.
func (h *Hub) Close() {
	h.closeOnce.Do(func() {
		h.mu.Lock()
		h.closing = true
		for client := range h.clients {
			close(client.send)
			delete(h.clients, client)
		}
		h.mu.Unlock()
	})
}

func (s *Server) handleWebSocket(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("team server: websocket upgrade: %v", err)
		return
	}
	client := &Client{
		conn: conn,
		hub:  s.hub,
		send: make(chan []byte, 256),
	}
	// Parse query params for project and member ID.
	q := r.URL.Query()
	client.projectID = q.Get("project_id")
	client.memberID = q.Get("member_id")
	if client.projectID == "" || client.memberID == "" {
		conn.WriteJSON(map[string]string{"error": "project_id and member_id required"})
		conn.Close()
		return
	}
	s.hub.register <- client

	// Start read/write pumps.
	go client.writePump()
	go client.readPump()
}

// readPump reads messages from the WebSocket connection.
func (c *Client) readPump() {
	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
	}()
	for {
		var msg struct {
			Type string `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if err := c.conn.ReadJSON(&msg); err != nil {
			return
		}
		switch msg.Type {
		case "heartbeat":
			var hb struct {
				CurrentTask  string `json:"current_task"`
				EditingFile  string `json:"editing_file"`
			}
			json.Unmarshal(msg.Data, &hb)
			c.hub.store.UpsertPresence(&Presence{
				MemberID:      c.memberID,
				ProjectID:     c.projectID,
				Online:        true,
				LastHeartbeat: time.Now(),
				CurrentTask:   hb.CurrentTask,
				EditingFile:   hb.EditingFile,
			})
			// Broadcast updated presence.
			presences, _ := c.hub.store.GetPresence(c.projectID)
			c.hub.broadcast <- ProjectEvent{
				ProjectID: c.projectID,
				Type:      "presence_update",
				Payload:   presences,
				CreatedAt: time.Now(),
			}

		case "file_intent":
			var fi struct {
				MemberID string `json:"member_id"`
				FilePath string `json:"file_path"`
				Intent   string `json:"intent"`
			}
			json.Unmarshal(msg.Data, &fi)
			if fi.Intent == "" {
				fi.Intent = "edit"
			}
			c.hub.store.SetFileIntent(fi.MemberID, c.projectID, fi.FilePath, fi.Intent)
			c.hub.broadcast <- ProjectEvent{
				ProjectID: c.projectID,
				Type:      "file_intent",
				Payload:   map[string]string{"member_id": fi.MemberID, "file_path": fi.FilePath, "intent": fi.Intent},
				CreatedAt: time.Now(),
			}

		case "decision":
			var dec struct {
				Content string `json:"content"`
				AuthorID string `json:"author_id"`
			}
			json.Unmarshal(msg.Data, &dec)
			d := &Decision{
				ID:        generateID("dec-"),
				ProjectID: c.projectID,
				Content:   dec.Content,
				AuthorID:  dec.AuthorID,
				CreatedAt: time.Now(),
			}
			c.hub.store.CreateDecision(d)
			c.hub.broadcast <- ProjectEvent{
				ProjectID: c.projectID,
				Type:      "decision_created",
				Payload:   d,
				CreatedAt: time.Now(),
			}
		}
	}
}

// writePump writes messages to the WebSocket connection.
func (c *Client) writePump() {
	defer func() {
		c.conn.Close()
	}()
	for {
		select {
		case message, ok := <-c.send:
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, message); err != nil {
				return
			}
		}
	}
}

// writeJSON encodes v as JSON and writes it to w with the given status.
func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("team server: write json: %v", err)
	}
}

// ---------- RBAC middleware ----------

// requireRole wraps a handler and requires the requesting member to have
// one of the allowed roles (e.g. "lead"). Member ID is read from the
// X-Member-ID header; if absent, falls back to the member_id query param.
func (s *Server) requireRole(next http.HandlerFunc, allowedRoles ...string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		memberID := r.Header.Get("X-Member-ID")
		if memberID == "" {
			memberID = r.URL.Query().Get("member_id")
		}
		if memberID == "" {
			http.Error(w, "X-Member-ID header or member_id query param required", http.StatusUnauthorized)
			return
		}
		// Extract project ID from path; may be empty for project creation.
		projectID := r.PathValue("id")
		var memberRole string
		if projectID != "" {
			members, err := s.store.GetMembers(projectID)
			if err != nil {
				http.Error(w, "failed to look up members", http.StatusInternalServerError)
				return
			}
			for _, m := range members {
				if m.MemberID == memberID {
					memberRole = m.Role
					break
				}
			}
			if memberRole == "" {
				http.Error(w, "not a member of this project", http.StatusForbidden)
				return
			}
		}
		allowed := false
		for _, role := range allowedRoles {
			if memberRole == role {
				allowed = true
				break
			}
		}
		if !allowed && projectID != "" {
			http.Error(w, "insufficient role: requires one of "+strings.Join(allowedRoles, ", "), http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

// ensure strings is imported
var _ = strings.TrimSpace

