package remote

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Role defines a user role with associated permissions.
type Role string

const (
	RoleAdmin    Role = "admin"
	RoleUser     Role = "user"
	RoleReadOnly Role = "readonly"
)

// Permission defines an action that can be authorized.
type Permission string

const (
	PermSubmitTask Permission = "submit_task"
	PermViewTask   Permission = "view_task"
	PermViewAll    Permission = "view_all_tasks"
	PermCancelTask Permission = "cancel_task"
	PermManageKeys Permission = "manage_keys"
	PermSystem     Permission = "system_admin"
)

// rolePermissions maps roles to their allowed permissions.
var rolePermissions = map[Role]map[Permission]bool{
	RoleAdmin: {
		PermSubmitTask: true,
		PermViewTask:   true,
		PermViewAll:    true,
		PermCancelTask: true,
		PermManageKeys: true,
		PermSystem:     true,
	},
	RoleUser: {
		PermSubmitTask: true,
		PermViewTask:   true,
		PermCancelTask: true,
	},
	RoleReadOnly: {
		PermViewTask:   true,
		PermViewAll:    true,
	},
}

// User represents an authenticated remote user.
type User struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Role     Role     `json:"role"`
	APIKey   string   `json:"api_key"`
	Active   bool     `json:"active"`
	Created  time.Time `json:"created"`
}

// APIKey represents a valid API key.
type APIKey struct {
	Key      string   `json:"key"`
	UserID   string   `json:"user_id"`
	Active   bool     `json:"active"`
	Created  time.Time `json:"created"`
	Expires  *time.Time `json:"expires,omitempty"`
}

// Task represents a remote task submission.
type Task struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	TaskType    string    `json:"task_type"`    // "command", "script", "query", etc.
	Payload     string    `json:"payload"`      // task input data
	Status      string    `json:"status"`       // pending, running, completed, failed, cancelled
	Result      string    `json:"result,omitempty"`
	Error       string    `json:"error,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	WebhookURL  string    `json:"webhook_url,omitempty"`
}

// TaskResult represents the result of a completed task.
type TaskResult struct {
	TaskID   string `json:"task_id"`
	Status   string `json:"status"`
	Result   string `json:"result,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Authenticator validates API keys and authenticates users.
type Authenticator struct {
	mu      sync.RWMutex
	users   map[string]*User       // user ID -> user
	keys    map[string]*APIKey     // API key -> key
	nextID  int
	dir     string
}

// NewAuthenticator creates a new authenticator.
func NewAuthenticator(dir string) *Authenticator {
	return &Authenticator{
		users: make(map[string]*User),
		keys:  make(map[string]*APIKey),
		dir:   dir,
	}
}

// Load loads users and keys from disk.
func (a *Authenticator) Load() error {
	a.mu.Lock()
	defer a.mu.Unlock()

	usersPath := filepath.Join(a.dir, "users.json")
	keysPath := filepath.Join(a.dir, "keys.json")

	if _, err := os.Stat(usersPath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(usersPath)
	if err != nil {
		return err
	}
	var users []*User
	if err := json.Unmarshal(data, &users); err == nil {
		for _, u := range users {
			a.users[u.ID] = u
			if u.ID > fmt.Sprintf("u-%d", a.nextID) {
				var n int
				fmt.Sscanf(u.ID, "u-%d", &n)
				if n >= a.nextID {
					a.nextID = n + 1
				}
			}
		}
	}

	if _, err := os.Stat(keysPath); os.IsNotExist(err) {
		return nil
	}

	data, err = os.ReadFile(keysPath)
	if err != nil {
		return err
	}
	var keys []*APIKey
	if err := json.Unmarshal(data, &keys); err == nil {
		for _, k := range keys {
			a.keys[k.Key] = k
		}
	}

	return nil
}

// Save persists users and keys to disk.
func (a *Authenticator) Save() error {
	a.mu.RLock()
	defer a.mu.RUnlock()

	if err := os.MkdirAll(a.dir, 0o755); err != nil {
		return err
	}

	users := make([]*User, 0, len(a.users))
	for _, u := range a.users {
		users = append(users, u)
	}
	data, err := json.MarshalIndent(users, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(a.dir, "users.json"), data, 0o644); err != nil {
		return err
	}

	keys := make([]*APIKey, 0, len(a.keys))
	for _, k := range a.keys {
		keys = append(keys, k)
	}
	data, err = json.MarshalIndent(keys, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(a.dir, "keys.json"), data, 0o644)
}

// CreateUser creates a new user with an API key.
func (a *Authenticator) CreateUser(name string, role Role) (*User, *APIKey, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.nextID++
	userID := fmt.Sprintf("u-%d", a.nextID)
	apiKey := generateAPIKey()

	user := &User{
		ID:      userID,
		Name:    name,
		Role:    role,
		APIKey:  apiKey,
		Active:  true,
		Created: time.Now(),
	}
	a.users[userID] = user

	key := &APIKey{
		Key:     apiKey,
		UserID:  userID,
		Active:  true,
		Created: time.Now(),
	}
	a.keys[apiKey] = key

	return user, key, nil
}

// Authenticate validates an API key and returns the associated user.
func (a *Authenticator) Authenticate(apiKey string) (*User, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	key, ok := a.keys[apiKey]
	if !ok || !key.Active {
		return nil, fmt.Errorf("invalid or inactive API key")
	}

	if key.Expires != nil && time.Now().After(*key.Expires) {
		return nil, fmt.Errorf("API key expired")
	}

	user, ok := a.users[key.UserID]
	if !ok || !user.Active {
		return nil, fmt.Errorf("user not found or inactive")
	}

	return user, nil
}

// CheckPermission verifies a user has a specific permission.
func CheckPermission(user *User, perm Permission) bool {
	perms, ok := rolePermissions[user.Role]
	if !ok {
		return false
	}
	return perms[perm]
}

// RevokeKey deactivates an API key.
func (a *Authenticator) RevokeKey(apiKey string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	key, ok := a.keys[apiKey]
	if !ok {
		return fmt.Errorf("API key not found")
	}
	key.Active = false
	return nil
}

// GetUser returns a user by ID.
func (a *Authenticator) GetUser(userID string) (*User, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	user, ok := a.users[userID]
	return user, ok
}

var keyCounter int

// generateAPIKey creates a unique API key.
func generateAPIKey() string {
	keyCounter++
	data := fmt.Sprintf("%d-%d", keyCounter, time.Now().UnixNano())
	hash := sha256.Sum256([]byte(data))
	return "ez_" + hex.EncodeToString(hash[:])
}

// TaskQueue manages remote task submissions.
type TaskQueue struct {
	mu      sync.RWMutex
	tasks   map[string]*Task
	nextID  int
	auth    *Authenticator
}

// NewTaskQueue creates a new task queue.
func NewTaskQueue(auth *Authenticator) *TaskQueue {
	return &TaskQueue{
		tasks: make(map[string]*Task),
		auth:  auth,
	}
}

// Submit creates a new task.
func (tq *TaskQueue) Submit(apiKey, taskType, payload, webhookURL string) (*Task, error) {
	user, err := tq.auth.Authenticate(apiKey)
	if err != nil {
		return nil, fmt.Errorf("authentication failed: %w", err)
	}

	if !CheckPermission(user, PermSubmitTask) {
		return nil, fmt.Errorf("user %s does not have permission to submit tasks", user.ID)
	}

	tq.mu.Lock()
	defer tq.mu.Unlock()

	tq.nextID++
	taskID := fmt.Sprintf("task-%d", tq.nextID)
	task := &Task{
		ID:         taskID,
		UserID:     user.ID,
		TaskType:   taskType,
		Payload:    payload,
		Status:     "pending",
		CreatedAt:  time.Now(),
		WebhookURL: webhookURL,
	}
	tq.tasks[taskID] = task
	return task, nil
}

// GetTask returns a task by ID.
func (tq *TaskQueue) GetTask(apiKey, taskID string) (*Task, error) {
	user, err := tq.auth.Authenticate(apiKey)
	if err != nil {
		return nil, fmt.Errorf("authentication failed: %w", err)
	}

	tq.mu.RLock()
	defer tq.mu.RUnlock()

	task, ok := tq.tasks[taskID]
	if !ok {
		return nil, fmt.Errorf("task not found")
	}

	// Users can only view their own tasks unless they have view_all
	if task.UserID != user.ID && !CheckPermission(user, PermViewAll) {
		return nil, fmt.Errorf("access denied to task %s", taskID)
	}

	return task, nil
}

// ListTasks returns tasks for a user.
func (tq *TaskQueue) ListTasks(apiKey string) ([]*Task, error) {
	user, err := tq.auth.Authenticate(apiKey)
	if err != nil {
		return nil, fmt.Errorf("authentication failed: %w", err)
	}

	tq.mu.RLock()
	defer tq.mu.RUnlock()

	var tasks []*Task
	for _, task := range tq.tasks {
		if task.UserID == user.ID || CheckPermission(user, PermViewAll) {
			tasks = append(tasks, task)
		}
	}
	return tasks, nil
}

// CancelTask cancels a pending task.
func (tq *TaskQueue) CancelTask(apiKey, taskID string) error {
	user, err := tq.auth.Authenticate(apiKey)
	if err != nil {
		return fmt.Errorf("authentication failed: %w", err)
	}

	if !CheckPermission(user, PermCancelTask) {
		return fmt.Errorf("user %s does not have permission to cancel tasks", user.ID)
	}

	tq.mu.Lock()
	defer tq.mu.Unlock()

	task, ok := tq.tasks[taskID]
	if !ok {
		return fmt.Errorf("task not found")
	}

	if task.UserID != user.ID && !CheckPermission(user, PermViewAll) {
		return fmt.Errorf("access denied to task %s", taskID)
	}

	if task.Status != "pending" {
		return fmt.Errorf("cannot cancel task in status %s", task.Status)
	}

	task.Status = "cancelled"
	now := time.Now()
	task.CompletedAt = &now
	return nil
}

// CompleteTask marks a task as completed with a result.
func (tq *TaskQueue) CompleteTask(taskID, result string) error {
	tq.mu.Lock()
	defer tq.mu.Unlock()

	task, ok := tq.tasks[taskID]
	if !ok {
		return fmt.Errorf("task not found")
	}

	task.Status = "completed"
	task.Result = result
	now := time.Now()
	task.CompletedAt = &now

	// Fire webhook if configured
	if task.WebhookURL != "" {
		go fireWebhook(task.WebhookURL, taskID, "completed", result, "")
	}
	return nil
}

// FailTask marks a task as failed with an error.
func (tq *TaskQueue) FailTask(taskID, errMsg string) error {
	tq.mu.Lock()
	defer tq.mu.Unlock()

	task, ok := tq.tasks[taskID]
	if !ok {
		return fmt.Errorf("task not found")
	}

	task.Status = "failed"
	task.Error = errMsg
	now := time.Now()
	task.CompletedAt = &now

	if task.WebhookURL != "" {
		go fireWebhook(task.WebhookURL, taskID, "failed", "", errMsg)
	}
	return nil
}

// GetStats returns task queue statistics.
type QueueStats struct {
	TotalTasks   int `json:"total_tasks"`
	PendingTasks int `json:"pending_tasks"`
	RunningTasks int `json:"running_tasks"`
	Completed    int `json:"completed"`
	Failed       int `json:"failed"`
	Cancelled    int `json:"cancelled"`
}

// Stats returns task queue statistics.
func (tq *TaskQueue) Stats() QueueStats {
	tq.mu.RLock()
	defer tq.mu.RUnlock()

	stats := QueueStats{}
	for _, task := range tq.tasks {
		stats.TotalTasks++
		switch task.Status {
		case "pending":
			stats.PendingTasks++
		case "running":
			stats.RunningTasks++
		case "completed":
			stats.Completed++
		case "failed":
			stats.Failed++
		case "cancelled":
			stats.Cancelled++
		}
	}
	return stats
}

// fireWebhook sends a POST notification to a webhook URL.
func fireWebhook(url, taskID, status, result, errMsg string) {
	payload := map[string]interface{}{
		"task_id": taskID,
		"status":  status,
		"result":  result,
		"error":   errMsg,
	}
	data, _ := json.Marshal(payload)
	http.Post(url, "application/json", strings.NewReader(string(data))) // nolint: errcheck
}

// HTTPHandler provides HTTP handlers for the remote control API.
type HTTPHandler struct {
	auth   *Authenticator
	queue  *TaskQueue
	mux    *http.ServeMux
}

// NewHTTPHandler creates a new HTTP handler.
func NewHTTPHandler(auth *Authenticator, queue *TaskQueue) *HTTPHandler {
	h := &HTTPHandler{
		auth: auth,
		queue: queue,
		mux: http.NewServeMux(),
	}
	h.routes()
	return h
}

func (h *HTTPHandler) routes() {
	h.mux.HandleFunc("/api/v1/auth/verify", h.handleVerify)
	h.mux.HandleFunc("/api/v1/tasks/submit", h.handleSubmit)
	h.mux.HandleFunc("/api/v1/tasks/", h.handleTask)
	h.mux.HandleFunc("/api/v1/tasks", h.handleListTasks)
	h.mux.HandleFunc("/api/v1/stats", h.handleStats)
	h.mux.HandleFunc("/api/v1/users", h.handleUsers)
	h.mux.HandleFunc("/api/v1/keys", h.handleKeys)
}

func (h *HTTPHandler) handleVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		APIKey string `json:"api_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	user, err := h.auth.Authenticate(body.APIKey)
	if err != nil {
		http.Error(w, "invalid API key", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"valid": true,
		"user":  user.ID,
		"role":  user.Role,
	})
}

func (h *HTTPHandler) handleSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		APIKey     string `json:"api_key"`
		TaskType   string `json:"task_type"`
		Payload    string `json:"payload"`
		WebhookURL string `json:"webhook_url,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	task, err := h.queue.Submit(body.APIKey, body.TaskType, body.Payload, body.WebhookURL)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(task)
}

func (h *HTTPHandler) handleTask(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 4 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	taskID := parts[3]

	switch r.Method {
	case http.MethodGet:
		var body struct {
			APIKey string `json:"api_key"`
		}
		if r.Body != nil {
			json.NewDecoder(r.Body).Decode(&body)
		}
		task, err := h.queue.GetTask(body.APIKey, taskID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(task)
	case http.MethodDelete:
		var body struct {
			APIKey string `json:"api_key"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		if err := h.queue.CancelTask(body.APIKey, taskID); err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "cancelled"})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (h *HTTPHandler) handleListTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		APIKey string `json:"api_key"`
	}
	if r.Body != nil {
		json.NewDecoder(r.Body).Decode(&body)
	}
	tasks, err := h.queue.ListTasks(body.APIKey)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(tasks)
}

func (h *HTTPHandler) handleStats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	stats := h.queue.Stats()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(stats)
}

func (h *HTTPHandler) handleUsers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (h *HTTPHandler) handleKeys(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// Mux returns the HTTP mux for mounting.
func (h *HTTPHandler) Mux() http.Handler {
	return h.mux
}

// RemoteControl wraps authenticator, task queue, and HTTP handler.
type RemoteControl struct {
	Auth   *Authenticator
	Queue  *TaskQueue
	HTTP   *HTTPHandler
}

// NewRemoteControl creates a new remote control system.
func NewRemoteControl(dir string) *RemoteControl {
	auth := NewAuthenticator(filepath.Join(dir, "auth"))
	queue := NewTaskQueue(auth)
	httpHandler := NewHTTPHandler(auth, queue)
	return &RemoteControl{
		Auth:  auth,
		Queue: queue,
		HTTP:  httpHandler,
	}
}

// Load loads all remote control state from disk.
func (rc *RemoteControl) Load() error {
	if err := rc.Auth.Load(); err != nil {
		return err
	}
	return nil
}

// Save saves all remote control state to disk.
func (rc *RemoteControl) Save() error {
	if err := rc.Auth.Save(); err != nil {
		return err
	}
	return nil
}
