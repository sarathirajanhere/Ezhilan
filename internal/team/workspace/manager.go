package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// MemberRole defines the role of a team member.
type MemberRole string

const (
	RoleOwner   MemberRole = "owner"
	RoleAdmin   MemberRole = "admin"
	RoleMember  MemberRole = "member"
	RoleViewer  MemberRole = "viewer"
)

// TeamMember represents a developer in a team project.
type TeamMember struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	EzhilanID      string    `json:"ezhilan_id"`     // unique identifier of their Ezhilan instance
	WorkspacePath  string    `json:"workspace_path"`  // isolated workspace directory
	Role           MemberRole `json:"role"`
	Skills         []string   `json:"skills"`
	Status         string    `json:"status"`         // online, offline, busy, away
	JoinedAt       time.Time  `json:"joined_at"`
	LastSeen       time.Time  `json:"last_seen"`
}

// Workspace represents an isolated developer workspace.
type Workspace struct {
	ID             string   `json:"id"`
	MemberID       string   `json:"member_id"`
	ProjectID      string   `json:"project_id"`
	Path           string   `json:"path"`             // absolute filesystem path
	AllowedPaths   []string `json:"allowed_paths"`    // paths this workspace can write to
	ReadOnlyPaths  []string `json:"read_only_paths"`  // paths this workspace can only read
	IsIsolated     bool     `json:"is_isolated"`      // if true, cannot write outside allowed paths
	CreatedAt      time.Time `json:"created_at"`
}

// PermissionCheck result for workspace access.
type PermissionCheck struct {
	Allowed    bool   `json:"allowed"`
	Reason     string `json:"reason,omitempty"`
	MemberID   string `json:"member_id"`
	WorkspaceID string `json:"workspace_id"`
	Path       string `json:"path"`
	Operation  string `json:"operation"` // read, write, delete
}

// Manager manages isolated workspaces and team members.
type Manager struct {
	mu          sync.RWMutex
	members     map[string]*TeamMember   // member_id -> member
	workspaces  map[string]*Workspace    // workspace_id -> workspace
	memberWorkspaces map[string]string     // member_id -> workspace_id
	dir         string
	nextMemberID int
	nextWorkspaceID int
}

// NewManager creates a new workspace manager.
func NewManager(dir string) *Manager {
	return &Manager{
		members:           make(map[string]*TeamMember),
		workspaces:        make(map[string]*Workspace),
		memberWorkspaces:  make(map[string]string),
		dir:               dir,
	}
}

// Load loads workspace data from disk.
func (m *Manager) Load() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	membersPath := filepath.Join(m.dir, "members.json")
	workspacesPath := filepath.Join(m.dir, "workspaces.json")

	if _, err := os.Stat(membersPath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(membersPath)
	if err != nil {
		return err
	}
	var members []*TeamMember
	if err := json.Unmarshal(data, &members); err == nil {
		for _, mem := range members {
			m.members[mem.ID] = mem
			if mem.ID > fmt.Sprintf("m-%d", m.nextMemberID) {
				var n int
				fmt.Sscanf(mem.ID, "m-%d", &n)
				if n >= m.nextMemberID {
					m.nextMemberID = n + 1
				}
			}
		}
	}

	if _, err := os.Stat(workspacesPath); os.IsNotExist(err) {
		return nil
	}

	data, err = os.ReadFile(workspacesPath)
	if err != nil {
		return err
	}
	var workspaces []*Workspace
	if err := json.Unmarshal(data, &workspaces); err == nil {
		for _, ws := range workspaces {
			m.workspaces[ws.ID] = ws
			m.memberWorkspaces[ws.MemberID] = ws.ID
			if ws.ID > fmt.Sprintf("w-%d", m.nextWorkspaceID) {
				var n int
				fmt.Sscanf(ws.ID, "w-%d", &n)
				if n >= m.nextWorkspaceID {
					m.nextWorkspaceID = n + 1
				}
			}
		}
	}

	return nil
}

// Save persists workspace data to disk.
func (m *Manager) Save() error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return err
	}

	members := make([]*TeamMember, 0, len(m.members))
	for _, mem := range m.members {
		members = append(members, mem)
	}
	data, err := json.MarshalIndent(members, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(m.dir, "members.json"), data, 0o644); err != nil {
		return err
	}

	workspaces := make([]*Workspace, 0, len(m.workspaces))
	for _, ws := range m.workspaces {
		workspaces = append(workspaces, ws)
	}
	data, err = json.MarshalIndent(workspaces, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(m.dir, "workspaces.json"), data, 0o644)
}

// AddMember adds a new team member.
func (m *Manager) AddMember(name, ezhilanID string, role MemberRole, skills []string) (*TeamMember, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.nextMemberID++
	memberID := fmt.Sprintf("m-%d", m.nextMemberID)

	member := &TeamMember{
		ID:         memberID,
		Name:       name,
		EzhilanID:  ezhilanID,
		Role:       role,
		Skills:     skills,
		Status:     "offline",
		JoinedAt:   time.Now(),
		LastSeen:   time.Now(),
	}
	m.members[memberID] = member
	return member, nil
}

// CreateWorkspace creates an isolated workspace for a member.
func (m *Manager) CreateWorkspace(memberID, projectID, basePath string) (*Workspace, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.members[memberID]; !ok {
		return nil, fmt.Errorf("member %s not found", memberID)
	}

	if _, exists := m.memberWorkspaces[memberID]; exists {
		return nil, fmt.Errorf("member %s already has a workspace", memberID)
	}

	m.nextWorkspaceID++
	workspaceID := fmt.Sprintf("w-%d", m.nextWorkspaceID)

	// Workspace path is isolated under basePath/memberID/
	workspacePath := filepath.Join(basePath, memberID)

	ws := &Workspace{
		ID:           workspaceID,
		MemberID:     memberID,
		ProjectID:    projectID,
		Path:         workspacePath,
		AllowedPaths: []string{workspacePath},
		ReadOnlyPaths: []string{},
		IsIsolated:   true,
		CreatedAt:    time.Now(),
	}

	// Create the directory on disk
	if err := os.MkdirAll(workspacePath, 0o755); err != nil {
		return nil, err
	}

	m.workspaces[workspaceID] = ws
	m.memberWorkspaces[memberID] = workspaceID
	return ws, nil
}

// GetMember returns a member by ID.
func (m *Manager) GetMember(memberID string) (*TeamMember, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	mem, ok := m.members[memberID]
	return mem, ok
}

// GetWorkspace returns a workspace by ID.
func (m *Manager) GetWorkspace(workspaceID string) (*Workspace, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ws, ok := m.workspaces[workspaceID]
	return ws, ok
}

// GetWorkspaceByMember returns the workspace for a member.
func (m *Manager) GetWorkspaceByMember(memberID string) (*Workspace, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	wsID, ok := m.memberWorkspaces[memberID]
	if !ok {
		return nil, false
	}
	ws, ok := m.workspaces[wsID]
	return ws, ok
}

// GetAllMembers returns all team members.
func (m *Manager) GetAllMembers() []*TeamMember {
	m.mu.RLock()
	defer m.mu.RUnlock()

	members := make([]*TeamMember, 0, len(m.members))
	for _, mem := range m.members {
		members = append(members, mem)
	}
	return members
}

// GetAllWorkspaces returns all workspaces.
func (m *Manager) GetAllWorkspaces() []*Workspace {
	m.mu.RLock()
	defer m.mu.RUnlock()

	workspaces := make([]*Workspace, 0, len(m.workspaces))
	for _, ws := range m.workspaces {
		workspaces = append(workspaces, ws)
	}
	return workspaces
}

// UpdateMemberStatus updates a member's online/busy status.
func (m *Manager) UpdateMemberStatus(memberID, status string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	member, ok := m.members[memberID]
	if !ok {
		return fmt.Errorf("member %s not found", memberID)
	}
	member.Status = status
	member.LastSeen = time.Now()
	return nil
}

// CheckWritePermission verifies if a member can write to a given path.
func (m *Manager) CheckWritePermission(memberID, path string) PermissionCheck {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ws, ok := m.workspaces[m.memberWorkspaces[memberID]]
	if !ok {
		return PermissionCheck{
			Allowed:   false,
			Reason:    "no workspace assigned",
			MemberID:  memberID,
			Path:      path,
			Operation: "write",
		}
	}

	// Check if path is within allowed paths
	for _, allowed := range ws.AllowedPaths {
		if strings.HasPrefix(path, allowed) {
			// Also check it's not in read-only paths
			for _, ro := range ws.ReadOnlyPaths {
				if strings.HasPrefix(path, ro) {
					return PermissionCheck{
						Allowed:   false,
						Reason:    "path is read-only",
						MemberID:  memberID,
						WorkspaceID: ws.ID,
						Path:      path,
						Operation: "write",
					}
				}
			}
			return PermissionCheck{
				Allowed:    true,
				MemberID:   memberID,
				WorkspaceID: ws.ID,
				Path:       path,
				Operation:  "write",
			}
		}
	}

	return PermissionCheck{
		Allowed:    false,
		Reason:     "path outside workspace isolation boundary",
		MemberID:   memberID,
		WorkspaceID: ws.ID,
		Path:       path,
		Operation:  "write",
	}
}

// CheckReadPermission verifies if a member can read a given path.
func (m *Manager) CheckReadPermission(memberID, path string) PermissionCheck {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ws, ok := m.workspaces[m.memberWorkspaces[memberID]]
	if !ok {
		return PermissionCheck{
			Allowed:   false,
			Reason:    "no workspace assigned",
			MemberID:  memberID,
			Path:      path,
			Operation: "read",
		}
	}

	// Members can read their own workspace and shared project paths
	for _, allowed := range append(ws.AllowedPaths, ws.ReadOnlyPaths...) {
		if strings.HasPrefix(path, allowed) {
			return PermissionCheck{
				Allowed:    true,
				MemberID:   memberID,
				WorkspaceID: ws.ID,
				Path:       path,
				Operation:  "read",
			}
		}
	}

	return PermissionCheck{
		Allowed:    false,
		Reason:     "path outside workspace",
		MemberID:   memberID,
		WorkspaceID: ws.ID,
		Path:       path,
		Operation:  "read",
	}
}

// AddAllowedPath adds a path that a workspace can write to (for controlled integration).
func (m *Manager) AddAllowedPath(memberID, path string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	wsID, ok := m.memberWorkspaces[memberID]
	if !ok {
		return fmt.Errorf("no workspace for member %s", memberID)
	}

	ws, ok := m.workspaces[wsID]
	if !ok {
		return fmt.Errorf("workspace %s not found", wsID)
	}

	// Avoid duplicates
	for _, p := range ws.AllowedPaths {
		if p == path {
			return nil
		}
	}
	ws.AllowedPaths = append(ws.AllowedPaths, path)
	return nil
}

// Stats returns workspace manager statistics.
type Stats struct {
	MemberCount   int `json:"member_count"`
	WorkspaceCount int `json:"workspace_count"`
}

// Stats returns workspace manager statistics.
func (m *Manager) Stats() Stats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return Stats{
		MemberCount:    len(m.members),
		WorkspaceCount: len(m.workspaces),
	}
}
