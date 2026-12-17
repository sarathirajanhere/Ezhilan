package server

import (
	"database/sql"
	"fmt"
	"log"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store is the persistent SQLite-backed store for team coordination.
type Store struct {
	db *sql.DB
}

// NewStore opens (or creates) the SQLite database at path and runs migrations.
func NewStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	// Enable WAL for better concurrent read/write performance.
	if _, err := db.Exec("PRAGMA journal_mode=WAL;"); err != nil {
		return nil, fmt.Errorf("set wal mode: %w", err)
	}
	if _, err := db.Exec("PRAGMA foreign_keys=ON;"); err != nil {
		return nil, fmt.Errorf("enable foreign keys: %w", err)
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close closes the database connection.
func (s *Store) Close() error {
	return s.db.Close()
}

// migrate runs schema creation and any future migrations.
func (s *Store) migrate() error {
	stmts := []string{
		// Projects table.
		`CREATE TABLE IF NOT EXISTS projects (
			id           TEXT PRIMARY KEY,
			name         TEXT NOT NULL,
			description  TEXT,
			owner_id     TEXT NOT NULL,
			status       TEXT NOT NULL DEFAULT 'active',
			created_at   TEXT NOT NULL,
			updated_at   TEXT NOT NULL
		)`,
		// Members table - who belongs to which project.
		`CREATE TABLE IF NOT EXISTS members (
			id         TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			member_id  TEXT NOT NULL,
			role       TEXT NOT NULL DEFAULT 'member',
			status     TEXT NOT NULL DEFAULT 'active',
			joined_at  TEXT NOT NULL,
			FOREIGN KEY (project_id) REFERENCES projects(id)
		)`,
		// Presence - who is currently online and what they're doing.
		`CREATE TABLE IF NOT EXISTS presence (
			member_id     TEXT PRIMARY KEY,
			project_id    TEXT NOT NULL,
			online        INTEGER NOT NULL DEFAULT 0,
			last_heartbeat TEXT NOT NULL,
			current_task  TEXT,
			editing_file  TEXT,
			FOREIGN KEY (project_id) REFERENCES projects(id)
		)`,
		// Durable event log - every state change is an immutable event.
		`CREATE TABLE IF NOT EXISTS events (
			id           TEXT PRIMARY KEY,
			project_id   TEXT NOT NULL,
			sequence     INTEGER NOT NULL,
			event_type   TEXT NOT NULL,
			actor_id     TEXT NOT NULL,
			entity_type  TEXT NOT NULL,
			entity_id    TEXT NOT NULL,
			payload      TEXT,
			created_at   TEXT NOT NULL,
			FOREIGN KEY (project_id) REFERENCES projects(id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_events_project_sequence ON events(project_id, sequence)`,
		// Tasks - shared task list for claiming.
		`CREATE TABLE IF NOT EXISTS tasks (
			id          TEXT PRIMARY KEY,
			project_id  TEXT NOT NULL,
			title       TEXT NOT NULL,
			description TEXT,
			status      TEXT NOT NULL DEFAULT 'open',
			owner_id    TEXT,
			created_at  TEXT NOT NULL,
			completed_at TEXT,
			FOREIGN KEY (project_id) REFERENCES projects(id)
		)`,
		// Decisions - shared decision log.
		`CREATE TABLE IF NOT EXISTS decisions (
			id        TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			content   TEXT NOT NULL,
			author_id TEXT NOT NULL,
			created_at TEXT NOT NULL,
			FOREIGN KEY (project_id) REFERENCES projects(id)
		)`,
		// File intents - "who is editing what" warnings.
		`CREATE TABLE IF NOT EXISTS file_intents (
			id         TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			member_id  TEXT NOT NULL,
			file_path  TEXT NOT NULL,
			intent     TEXT NOT NULL DEFAULT 'edit',
			updated_at TEXT NOT NULL,
			FOREIGN KEY (project_id) REFERENCES projects(id)
		)`,
		// Invite codes - single-use, time-limited join tokens.
		`CREATE TABLE IF NOT EXISTS invite_codes (
			code       TEXT PRIMARY KEY,
			project_id TEXT NOT NULL,
			used       INTEGER NOT NULL DEFAULT 0,
			expires_at TEXT NOT NULL,
			created_at TEXT NOT NULL,
			FOREIGN KEY (project_id) REFERENCES projects(id)
		)`,
		// Handoffs - task transfer between members.
		`CREATE TABLE IF NOT EXISTS handoffs (
			id          TEXT PRIMARY KEY,
			project_id  TEXT NOT NULL,
			task_id     TEXT NOT NULL,
			from_id     TEXT NOT NULL,
			to_id       TEXT NOT NULL,
			content     TEXT NOT NULL,
			status      TEXT NOT NULL DEFAULT 'pending',
			created_at  TEXT NOT NULL,
			accepted_at TEXT,
			FOREIGN KEY (project_id) REFERENCES projects(id)
		)`,
		// Worktrees - Git worktree and branch tracking per task.
		`CREATE TABLE IF NOT EXISTS worktrees (
			id           TEXT PRIMARY KEY,
			project_id   TEXT NOT NULL,
			task_id      TEXT NOT NULL,
			member_id    TEXT NOT NULL,
			branch       TEXT NOT NULL,
			worktree_path TEXT NOT NULL,
			commit_sha   TEXT,
			status       TEXT NOT NULL DEFAULT 'active',
			created_at   TEXT NOT NULL,
			updated_at   TEXT NOT NULL,
			FOREIGN KEY (project_id) REFERENCES projects(id)
		)`,
		// Pending operations - offline sync queue for members who reconnect.
		`CREATE TABLE IF NOT EXISTS pending_ops (
			id           TEXT PRIMARY KEY,
			project_id   TEXT NOT NULL,
			member_id    TEXT NOT NULL,
			op_type      TEXT NOT NULL,
			op_payload   TEXT NOT NULL,
			base_revision TEXT,
			idempotency_key TEXT NOT NULL,
			status       TEXT NOT NULL DEFAULT 'pending',
			created_at   TEXT NOT NULL,
			processed_at TEXT,
			FOREIGN KEY (project_id) REFERENCES projects(id)
		)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("migration statement failed: %w", err)
		}
	}
	log.Println("team store: migrations complete")
	return nil
}

// Project represents a shared project.
type Project struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	OwnerID     string    `json:"owner_id"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// CreateProject inserts a new project.
func (s *Store) CreateProject(p *Project) error {
	_, err := s.db.Exec(
		`INSERT INTO projects (id, name, description, owner_id, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Description, p.OwnerID, p.Status, p.CreatedAt.Format(time.RFC3339), p.UpdatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert project: %w", err)
	}
	// Owner is automatically a member with lead role.
	if err := s.AddMember(p.ID, p.OwnerID, "lead"); err != nil {
		return fmt.Errorf("add owner as member: %w", err)
	}
	return nil
}

// GetProject returns a project by ID.
func (s *Store) GetProject(id string) (*Project, error) {
	row := s.db.QueryRow(
		`SELECT id, name, description, owner_id, status, created_at, updated_at
		 FROM projects WHERE id = ?`, id,
	)
	var p Project
	var createdAt, updatedAt string
	if err := row.Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.Status, &createdAt, &updatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("project %s not found", id)
		}
		return nil, fmt.Errorf("scan project: %w", err)
	}
	p.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	p.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	return &p, nil
}

// ListProjects returns all projects.
func (s *Store) ListProjects() ([]*Project, error) {
	rows, err := s.db.Query(
		`SELECT id, name, description, owner_id, status, created_at, updated_at
		 FROM projects ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("query projects: %w", err)
	}
	defer rows.Close()
	var projects []*Project
	for rows.Next() {
		var p Project
		var createdAt, updatedAt string
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.OwnerID, &p.Status, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}
		p.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		p.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
		projects = append(projects, &p)
	}
	return projects, nil
}

// Member represents a project member.
type Member struct {
	ID       string    `json:"id"`
	ProjectID string   `json:"project_id"`
	MemberID string    `json:"member_id"`
	Role     string    `json:"role"`
	Status   string    `json:"status"`
	JoinedAt time.Time `json:"joined_at"`
}

// AddMember adds a member to a project.
func (s *Store) AddMember(projectID, memberID, role string) error {
	id := generateID("member-")
	_, err := s.db.Exec(
		`INSERT INTO members (id, project_id, member_id, role, status, joined_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		id, projectID, memberID, role, "active", time.Now().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert member: %w", err)
	}
	return nil
}

// GetMembers returns all members of a project.
func (s *Store) GetMembers(projectID string) ([]*Member, error) {
	rows, err := s.db.Query(
		`SELECT id, project_id, member_id, role, status, joined_at
		 FROM members WHERE project_id = ? ORDER BY joined_at`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query members: %w", err)
	}
	defer rows.Close()
	var members []*Member
	for rows.Next() {
		var m Member
		var joinedAt string
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.MemberID, &m.Role, &m.Status, &joinedAt); err != nil {
			return nil, fmt.Errorf("scan member: %w", err)
		}
		m.JoinedAt, _ = time.Parse(time.RFC3339, joinedAt)
		members = append(members, &m)
	}
	return members, nil
}

// Presence represents a member's online status.
type Presence struct {
	MemberID     string    `json:"member_id"`
	ProjectID    string    `json:"project_id"`
	Online       bool      `json:"online"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
	CurrentTask  string    `json:"current_task,omitempty"`
	EditingFile  string    `json:"editing_file,omitempty"`
}

// UpsertPresence inserts or updates a member's presence.
func (s *Store) UpsertPresence(p *Presence) error {
	_, err := s.db.Exec(
		`INSERT INTO presence (member_id, project_id, online, last_heartbeat, current_task, editing_file)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(member_id) DO UPDATE SET
		   online=excluded.online,
		   last_heartbeat=excluded.last_heartbeat,
		   current_task=excluded.current_task,
		   editing_file=excluded.editing_file`,
		p.MemberID, p.ProjectID, boolToInt(p.Online), p.LastHeartbeat.Format(time.RFC3339), p.CurrentTask, p.EditingFile,
	)
	if err != nil {
		return fmt.Errorf("upsert presence: %w", err)
	}
	return nil
}

// GetPresence returns presence for all members of a project.
func (s *Store) GetPresence(projectID string) ([]*Presence, error) {
	rows, err := s.db.Query(
		`SELECT member_id, project_id, online, last_heartbeat, current_task, editing_file
		 FROM presence WHERE project_id = ?`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query presence: %w", err)
	}
	defer rows.Close()
	var presences []*Presence
	for rows.Next() {
		var p Presence
		var online int
		var lastHeartbeat string
		if err := rows.Scan(&p.MemberID, &p.ProjectID, &online, &lastHeartbeat, &p.CurrentTask, &p.EditingFile); err != nil {
			return nil, fmt.Errorf("scan presence: %w", err)
		}
		p.Online = online == 1
		p.LastHeartbeat, _ = time.Parse(time.RFC3339, lastHeartbeat)
		presences = append(presences, &p)
	}
	return presences, nil
}

// SetOffline marks a member as offline.
func (s *Store) SetOffline(memberID string) error {
	_, err := s.db.Exec(
		`UPDATE presence SET online = 0 WHERE member_id = ?`, memberID,
	)
	if err != nil {
		return fmt.Errorf("set offline: %w", err)
	}
	return nil
}

// Event represents a durable coordination event.
type Event struct {
	ID         string    `json:"id"`
	ProjectID  string    `json:"project_id"`
	Sequence   int       `json:"sequence"`
	EventType  string    `json:"event_type"`
	ActorID    string    `json:"actor_id"`
	EntityType string    `json:"entity_type"`
	EntityID   string    `json:"entity_id"`
	Payload    string    `json:"payload,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// AppendEvent appends a new event to the durable log and returns it with its sequence.
func (s *Store) AppendEvent(projectID, eventType, actorID, entityType, entityID, payload string) (*Event, error) {
	// Get the next sequence number for this project.
	var lastSeq int
	row := s.db.QueryRow(`SELECT COALESCE(MAX(sequence), 0) FROM events WHERE project_id = ?`, projectID)
	if err := row.Scan(&lastSeq); err != nil {
		return nil, fmt.Errorf("get last sequence: %w", err)
	}
	seq := lastSeq + 1

	id := generateID("evt-")
	event := &Event{
		ID:         id,
		ProjectID:  projectID,
		Sequence:   seq,
		EventType:  eventType,
		ActorID:    actorID,
		EntityType: entityType,
		EntityID:   entityID,
		Payload:    payload,
		CreatedAt:  time.Now(),
	}
	_, err := s.db.Exec(
		`INSERT INTO events (id, project_id, sequence, event_type, actor_id, entity_type, entity_id, payload, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		event.ID, event.ProjectID, event.Sequence, event.EventType, event.ActorID, event.EntityType, event.EntityID, event.Payload, event.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return nil, fmt.Errorf("insert event: %w", err)
	}
	return event, nil
}

// GetEventsSince returns events for a project with sequence > since, ordered by sequence.
func (s *Store) GetEventsSince(projectID string, since int) ([]*Event, error) {
	rows, err := s.db.Query(
		`SELECT id, project_id, sequence, event_type, actor_id, entity_type, entity_id, payload, created_at
		 FROM events WHERE project_id = ? AND sequence > ?
		 ORDER BY sequence ASC`,
		projectID, since,
	)
	if err != nil {
		return nil, fmt.Errorf("query events: %w", err)
	}
	defer rows.Close()
	var events []*Event
	for rows.Next() {
		var e Event
		var createdAt, payload sql.NullString
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.Sequence, &e.EventType, &e.ActorID, &e.EntityType, &e.EntityID, &payload, &createdAt); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		if payload.Valid {
			e.Payload = payload.String
		}
		if createdAt.Valid {
			e.CreatedAt, _ = time.Parse(time.RFC3339, createdAt.String)
		}
		events = append(events, &e)
	}
	return events, nil
}

// Task represents a shared task.
type Task struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	OwnerID     string    `json:"owner_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	CompletedAt time.Time `json:"completed_at,omitempty"`
}

// CreateTask creates a new task.
func (s *Store) CreateTask(t *Task) error {
	_, err := s.db.Exec(
		`INSERT INTO tasks (id, project_id, title, description, status, owner_id, created_at, completed_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		t.ID, t.ProjectID, t.Title, t.Description, t.Status, t.OwnerID, t.CreatedAt.Format(time.RFC3339), nil,
	)
	if err != nil {
		return fmt.Errorf("insert task: %w", err)
	}
	if _, err := s.AppendEvent(t.ProjectID, "task_created", t.OwnerID, "task", t.ID, ""); err != nil {
		return fmt.Errorf("append task_created event: %w", err)
	}
	return nil
}

// ClaimTask assigns a task to a member.
func (s *Store) ClaimTask(taskID, memberID string) error {
	_, err := s.db.Exec(
		`UPDATE tasks SET owner_id = ?, status = 'claimed' WHERE id = ? AND status = 'open'`,
		memberID, taskID,
	)
	if err != nil {
		return fmt.Errorf("claim task: %w", err)
	}
	return nil
}

// GetTasks returns all tasks for a project.
func (s *Store) GetTasks(projectID string) ([]*Task, error) {
	rows, err := s.db.Query(
		`SELECT id, project_id, title, description, status, owner_id, created_at, completed_at
		 FROM tasks WHERE project_id = ? ORDER BY created_at`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query tasks: %w", err)
	}
	defer rows.Close()
	var tasks []*Task
	for rows.Next() {
		var t Task
		var createdAt, completedAt sql.NullString
		var ownerID sql.NullString
		if err := rows.Scan(&t.ID, &t.ProjectID, &t.Title, &t.Description, &t.Status, &ownerID, &createdAt, &completedAt); err != nil {
			return nil, fmt.Errorf("scan task: %w", err)
		}
		if ownerID.Valid {
			t.OwnerID = ownerID.String
		}
		t.CreatedAt, _ = time.Parse(time.RFC3339, createdAt.String)
		if completedAt.Valid {
			t.CompletedAt, _ = time.Parse(time.RFC3339, completedAt.String)
		}
		tasks = append(tasks, &t)
	}
	return tasks, nil
}

// Decision represents a shared project decision.
type Decision struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"project_id"`
	Content   string    `json:"content"`
	AuthorID  string    `json:"author_id"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateDecision creates a new decision entry.
func (s *Store) CreateDecision(d *Decision) error {
	_, err := s.db.Exec(
		`INSERT INTO decisions (id, project_id, content, author_id, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		d.ID, d.ProjectID, d.Content, d.AuthorID, d.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert decision: %w", err)
	}
	if _, err := s.AppendEvent(d.ProjectID, "decision_created", d.AuthorID, "decision", d.ID, d.Content); err != nil {
		return fmt.Errorf("append decision_created event: %w", err)
	}
	return nil
}

// GetDecisions returns all decisions for a project.
func (s *Store) GetDecisions(projectID string) ([]*Decision, error) {
	rows, err := s.db.Query(
		`SELECT id, project_id, content, author_id, created_at
		 FROM decisions WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query decisions: %w", err)
	}
	defer rows.Close()
	var decisions []*Decision
	for rows.Next() {
		var d Decision
		var createdAt string
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.Content, &d.AuthorID, &createdAt); err != nil {
			return nil, fmt.Errorf("scan decision: %w", err)
		}
		d.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		decisions = append(decisions, &d)
	}
	return decisions, nil
}

// FileIntent represents "who is editing what".
type FileIntent struct {
	ID        string    `json:"id"`
	ProjectID string    `json:"project_id"`
	MemberID  string    `json:"member_id"`
	FilePath  string    `json:"file_path"`
	Intent    string    `json:"intent"`
	UpdatedAt time.Time `json:"updated_at"`
}

// SetFileIntent records that a member is editing a file.
func (s *Store) SetFileIntent(memberID, projectID, filePath, intent string) error {
	id := generateID("fi-")
	_, err := s.db.Exec(
		`INSERT INTO file_intents (id, project_id, member_id, file_path, intent, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   intent=excluded.intent,
		   updated_at=excluded.updated_at`,
		id, projectID, memberID, filePath, intent, time.Now().Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("set file intent: %w", err)
	}
	return nil
}

// GetFileIntents returns all active file intents for a project.
func (s *Store) GetFileIntents(projectID string) ([]*FileIntent, error) {
	rows, err := s.db.Query(
		`SELECT id, project_id, member_id, file_path, intent, updated_at
		 FROM file_intents WHERE project_id = ?`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query file intents: %w", err)
	}
	defer rows.Close()
	var intents []*FileIntent
	for rows.Next() {
		var f FileIntent
		var updatedAt string
		if err := rows.Scan(&f.ID, &f.ProjectID, &f.MemberID, &f.FilePath, &f.Intent, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan file intent: %w", err)
		}
		f.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
		intents = append(intents, &f)
	}
	return intents, nil
}

// ClearFileIntent removes a file intent for a member.
func (s *Store) ClearFileIntent(memberID, filePath string) error {
	_, err := s.db.Exec(
		`DELETE FROM file_intents WHERE member_id = ? AND file_path = ?`,
		memberID, filePath,
	)
	if err != nil {
		return fmt.Errorf("clear file intent: %w", err)
	}
	return nil
}

// InviteCode represents a single-use join token.
type InviteCode struct {
	Code      string    `json:"code"`
	ProjectID string    `json:"project_id"`
	Used      bool      `json:"used"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateInviteCode generates a new invite code for a project.
func (s *Store) CreateInviteCode(projectID string, ttl time.Duration) (*InviteCode, error) {
	code := generateInviteCode()
	ic := &InviteCode{
		Code:      code,
		ProjectID: projectID,
		Used:      false,
		ExpiresAt: time.Now().Add(ttl),
		CreatedAt: time.Now(),
	}
	_, err := s.db.Exec(
		`INSERT INTO invite_codes (code, project_id, used, expires_at, created_at)
		 VALUES (?, ?, ?, ?, ?)`,
		ic.Code, ic.ProjectID, boolToInt(ic.Used), ic.ExpiresAt.Format(time.RFC3339), ic.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return nil, fmt.Errorf("insert invite code: %w", err)
	}
	return ic, nil
}

// ValidateInviteCode checks an invite code and returns the project ID if valid.
func (s *Store) ValidateInviteCode(code string) (string, error) {
	row := s.db.QueryRow(
		`SELECT project_id, used, expires_at FROM invite_codes WHERE code = ?`,
		code,
	)
	var projectID string
	var used int
	var expiresAt string
	if err := row.Scan(&projectID, &used, &expiresAt); err != nil {
		if err == sql.ErrNoRows {
			return "", fmt.Errorf("invite code not found")
		}
		return "", fmt.Errorf("scan invite code: %w", err)
	}
	if used == 1 {
		return "", fmt.Errorf("invite code already used")
	}
	expires, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return "", fmt.Errorf("parse expiry: %w", err)
	}
	if time.Now().After(expires) {
		return "", fmt.Errorf("invite code expired")
	}
	return projectID, nil
}

// MarkInviteCodeUsed marks an invite code as used.
func (s *Store) MarkInviteCodeUsed(code string) error {
	_, err := s.db.Exec(
		`UPDATE invite_codes SET used = 1 WHERE code = ?`,
		code,
	)
	if err != nil {
		return fmt.Errorf("mark invite code used: %w", err)
	}
	return nil
}

// boolToInt converts bool to int for SQLite.
func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// generateID creates a simple prefixed ID.
func generateID(prefix string) string {
	return fmt.Sprintf("%s%d", prefix, time.Now().UnixNano())
}

// generateInviteCode creates a short, human-readable invite code.
func generateInviteCode() string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	for i := range b {
		b[i] = chars[time.Now().UnixNano()%int64(len(chars))]
		// nolint:staticcheck // simple code, not crypto
		_ = b[i]
	}
	// Use a simple deterministic-ish code based on time for uniqueness
	code := strings.ReplaceAll(fmt.Sprintf("%x", time.Now().UnixNano()), "-", "")[:8]
	return code
}

// Health checks the database connection.
func (s *Store) Health() error {
	return s.db.Ping()
}

// Handoff represents a task handoff between members.
type Handoff struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	TaskID      string    `json:"task_id"`
	FromID      string    `json:"from_id"`
	ToID        string    `json:"to_id"`
	Content     string    `json:"content"`      // done, broken, next steps
	Status      string    `json:"status"`       // pending, accepted, rejected
	CreatedAt   time.Time `json:"created_at"`
	AcceptedAt  time.Time `json:"accepted_at,omitempty"`
}

// CreateHandoff creates a new handoff record.
func (s *Store) CreateHandoff(h *Handoff) error {
	_, err := s.db.Exec(
		`INSERT INTO handoffs (id, project_id, task_id, from_id, to_id, content, status, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		h.ID, h.ProjectID, h.TaskID, h.FromID, h.ToID, h.Content, h.Status, h.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert handoff: %w", err)
	}
	if _, err := s.AppendEvent(h.ProjectID, "handoff_created", h.FromID, "handoff", h.ID, h.Content); err != nil {
		return fmt.Errorf("append handoff_created event: %w", err)
	}
	return nil
}

// AcceptHandoff marks a handoff as accepted by the receiving member.
func (s *Store) AcceptHandoff(handoffID, toID string) error {
	_, err := s.db.Exec(
		`UPDATE handoffs SET status = 'accepted', accepted_at = ? WHERE id = ? AND to_id = ? AND status = 'pending'`,
		time.Now().Format(time.RFC3339), handoffID, toID,
	)
	if err != nil {
		return fmt.Errorf("accept handoff: %w", err)
	}
	return nil
}

// GetHandoffs returns all handoffs for a project.
func (s *Store) GetHandoffs(projectID string) ([]*Handoff, error) {
	rows, err := s.db.Query(
		`SELECT id, project_id, task_id, from_id, to_id, content, status, created_at, accepted_at
		 FROM handoffs WHERE project_id = ? ORDER BY created_at DESC`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query handoffs: %w", err)
	}
	defer rows.Close()
	var handoffs []*Handoff
	for rows.Next() {
		var h Handoff
		var createdAt, acceptedAt sql.NullString
		if err := rows.Scan(&h.ID, &h.ProjectID, &h.TaskID, &h.FromID, &h.ToID, &h.Content, &h.Status, &createdAt, &acceptedAt); err != nil {
			return nil, fmt.Errorf("scan handoff: %w", err)
		}
		h.CreatedAt, _ = time.Parse(time.RFC3339, createdAt.String)
		if acceptedAt.Valid {
			h.AcceptedAt, _ = time.Parse(time.RFC3339, acceptedAt.String)
		}
		handoffs = append(handoffs, &h)
	}
	return handoffs, nil
}

// StalePresence returns presence records whose last heartbeat is older than threshold.
func (s *Store) StalePresence(threshold time.Duration) ([]*Presence, error) {
	cutoff := time.Now().Add(-threshold).Format(time.RFC3339)
	rows, err := s.db.Query(
		`SELECT member_id, project_id, online, last_heartbeat, current_task, editing_file
		 FROM presence WHERE online = 1 AND last_heartbeat < ?`,
		cutoff,
	)
	if err != nil {
		return nil, fmt.Errorf("query stale presence: %w", err)
	}
	defer rows.Close()
	var presences []*Presence
	for rows.Next() {
		var p Presence
		var online int
		var lastHeartbeat string
		if err := rows.Scan(&p.MemberID, &p.ProjectID, &online, &lastHeartbeat, &p.CurrentTask, &p.EditingFile); err != nil {
			return nil, fmt.Errorf("scan presence: %w", err)
		}
		p.Online = online == 1
		p.LastHeartbeat, _ = time.Parse(time.RFC3339, lastHeartbeat)
		presences = append(presences, &p)
	}
	return presences, nil
}

// ReleaseTasksForMember releases all tasks claimed by a member (sets back to open).
func (s *Store) ReleaseTasksForMember(memberID string) ([]string, error) {
	rows, err := s.db.Query(
		`SELECT id FROM tasks WHERE owner_id = ? AND status != 'open'`,
		memberID,
	)
	if err != nil {
		return nil, fmt.Errorf("query tasks for member: %w", err)
	}
	defer rows.Close()
	var released []string
	for rows.Next() {
		var taskID string
		if err := rows.Scan(&taskID); err != nil {
			return nil, fmt.Errorf("scan task id: %w", err)
		}
		released = append(released, taskID)
	}
	for _, taskID := range released {
		if _, err := s.db.Exec(
			`UPDATE tasks SET owner_id = '', status = 'open' WHERE id = ?`,
			taskID,
		); err != nil {
			return nil, fmt.Errorf("release task %s: %w", taskID, err)
		}
		if _, err := s.AppendEvent("", "task_released", memberID, "task", taskID, ""); err != nil {
			return nil, fmt.Errorf("append task_released event: %w", err)
		}
	}
	return released, nil
}

// ClearFileIntentsForMember removes all file intents for a member.
func (s *Store) ClearFileIntentsForMember(memberID string) error {
	_, err := s.db.Exec(
		`DELETE FROM file_intents WHERE member_id = ?`,
		memberID,
	)
	if err != nil {
		return fmt.Errorf("clear file intents: %w", err)
	}
	return nil
}

// Worktree tracks a Git worktree and branch for a task.
type Worktree struct {
	ID           string    `json:"id"`
	ProjectID    string    `json:"project_id"`
	TaskID       string    `json:"task_id"`
	MemberID     string    `json:"member_id"`
	Branch       string    `json:"branch"`
	WorktreePath string    `json:"worktree_path"`
	CommitSHA    string    `json:"commit_sha,omitempty"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// CreateWorktree registers a new Git worktree for a task.
func (s *Store) CreateWorktree(w *Worktree) error {
	_, err := s.db.Exec(
		`INSERT INTO worktrees (id, project_id, task_id, member_id, branch, worktree_path, commit_sha, status, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		w.ID, w.ProjectID, w.TaskID, w.MemberID, w.Branch, w.WorktreePath, w.CommitSHA, w.Status, w.CreatedAt.Format(time.RFC3339), w.UpdatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert worktree: %w", err)
	}
	if _, err := s.AppendEvent(w.ProjectID, "worktree_created", w.MemberID, "worktree", w.ID, w.Branch); err != nil {
		return fmt.Errorf("append worktree_created event: %w", err)
	}
	return nil
}

// GetWorktrees returns all worktrees for a project.
func (s *Store) GetWorktrees(projectID string) ([]*Worktree, error) {
	rows, err := s.db.Query(
		`SELECT id, project_id, task_id, member_id, branch, worktree_path, commit_sha, status, created_at, updated_at
		 FROM worktrees WHERE project_id = ? ORDER BY created_at`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query worktrees: %w", err)
	}
	defer rows.Close()
	var worktrees []*Worktree
	for rows.Next() {
		var w Worktree
		var createdAt, updatedAt string
		var commitSHA sql.NullString
		if err := rows.Scan(&w.ID, &w.ProjectID, &w.TaskID, &w.MemberID, &w.Branch, &w.WorktreePath, &commitSHA, &w.Status, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("scan worktree: %w", err)
		}
		if commitSHA.Valid {
			w.CommitSHA = commitSHA.String
		}
		w.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
		w.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
		worktrees = append(worktrees, &w)
	}
	return worktrees, nil
}

// GetWorktree returns a worktree by ID.
func (s *Store) GetWorktree(worktreeID string) (*Worktree, error) {
	row := s.db.QueryRow(
		`SELECT id, project_id, task_id, member_id, branch, worktree_path, commit_sha, status, created_at, updated_at
		 FROM worktrees WHERE id = ?`,
		worktreeID,
	)
	var w Worktree
	var createdAt, updatedAt string
	var commitSHA sql.NullString
	if err := row.Scan(&w.ID, &w.ProjectID, &w.TaskID, &w.MemberID, &w.Branch, &w.WorktreePath, &commitSHA, &w.Status, &createdAt, &updatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("worktree %s not found", worktreeID)
		}
		return nil, fmt.Errorf("scan worktree: %w", err)
	}
	if commitSHA.Valid {
		w.CommitSHA = commitSHA.String
	}
	w.CreatedAt, _ = time.Parse(time.RFC3339, createdAt)
	w.UpdatedAt, _ = time.Parse(time.RFC3339, updatedAt)
	return &w, nil
}

// UpdateWorktreeCommit updates the commit SHA for a worktree.
func (s *Store) UpdateWorktreeCommit(worktreeID, commitSHA string) error {
	_, err := s.db.Exec(
		`UPDATE worktrees SET commit_sha = ?, updated_at = ? WHERE id = ?`,
		commitSHA, time.Now().Format(time.RFC3339), worktreeID,
	)
	if err != nil {
		return fmt.Errorf("update worktree commit: %w", err)
	}
	return nil
}

// RemoveWorktree marks a worktree as removed.
func (s *Store) RemoveWorktree(worktreeID string) error {
	_, err := s.db.Exec(
		`UPDATE worktrees SET status = 'removed', updated_at = ? WHERE id = ?`,
		time.Now().Format(time.RFC3339), worktreeID,
	)
	if err != nil {
		return fmt.Errorf("remove worktree: %w", err)
	}
	return nil
}

// PendingOp represents an offline operation queued for sync on reconnect.
type PendingOp struct {
	ID            string    `json:"id"`
	ProjectID     string    `json:"project_id"`
	MemberID      string    `json:"member_id"`
	OpType        string    `json:"op_type"`        // e.g. "file_intent", "decision", "task_claim"
	OpPayload     string    `json:"op_payload"`     // JSON payload of the operation
	BaseRevision  string    `json:"base_revision"`  // entity revision this op was based on
	IdempotencyKey string   `json:"idempotency_key"` // unique key to prevent duplicate execution
	Status        string    `json:"status"`         // pending, processed, rejected
	CreatedAt     time.Time `json:"created_at"`
	ProcessedAt   time.Time `json:"processed_at,omitempty"`
}

// CreatePendingOp queues an offline operation.
func (s *Store) CreatePendingOp(op *PendingOp) error {
	_, err := s.db.Exec(
		`INSERT INTO pending_ops (id, project_id, member_id, op_type, op_payload, base_revision, idempotency_key, status, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		op.ID, op.ProjectID, op.MemberID, op.OpType, op.OpPayload, op.BaseRevision, op.IdempotencyKey, op.Status, op.CreatedAt.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("insert pending op: %w", err)
	}
	return nil
}

// GetPendingOps returns all pending ops for a member.
func (s *Store) GetPendingOps(memberID string) ([]*PendingOp, error) {
	rows, err := s.db.Query(
		`SELECT id, project_id, member_id, op_type, op_payload, base_revision, idempotency_key, status, created_at, processed_at
		 FROM pending_ops WHERE member_id = ? AND status = 'pending'
		 ORDER BY created_at`,
		memberID,
	)
	if err != nil {
		return nil, fmt.Errorf("query pending ops: %w", err)
	}
	defer rows.Close()
	var ops []*PendingOp
	for rows.Next() {
		var op PendingOp
		var createdAt, processedAt sql.NullString
		if err := rows.Scan(&op.ID, &op.ProjectID, &op.MemberID, &op.OpType, &op.OpPayload, &op.BaseRevision, &op.IdempotencyKey, &op.Status, &createdAt, &processedAt); err != nil {
			return nil, fmt.Errorf("scan pending op: %w", err)
		}
		op.CreatedAt, _ = time.Parse(time.RFC3339, createdAt.String)
		if processedAt.Valid {
			op.ProcessedAt, _ = time.Parse(time.RFC3339, processedAt.String)
		}
		ops = append(ops, &op)
	}
	return ops, nil
}

// MarkPendingOpProcessed marks a pending op as processed.
func (s *Store) MarkPendingOpProcessed(opID string) error {
	_, err := s.db.Exec(
		`UPDATE pending_ops SET status = 'processed', processed_at = ? WHERE id = ?`,
		time.Now().Format(time.RFC3339), opID,
	)
	if err != nil {
		return fmt.Errorf("mark pending op processed: %w", err)
	}
	return nil
}

// CheckPendingOpExists checks if an idempotency key has already been processed.
func (s *Store) CheckPendingOpExists(idempotencyKey string) (bool, error) {
	var count int
	row := s.db.QueryRow(`SELECT COUNT(*) FROM pending_ops WHERE idempotency_key = ? AND status = 'processed'`, idempotencyKey)
	if err := row.Scan(&count); err != nil {
		return false, fmt.Errorf("check pending op: %w", err)
	}
	return count > 0, nil
}
