package workspace

import (
	"path/filepath"
	"testing"
	"time"
)

func TestManagerAddMember(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	member, err := m.AddMember("alice", "ezhilan-alice-1", RoleMember, []string{"go", "react"})
	if err != nil {
		t.Fatalf("add member: %v", err)
	}
	if member.ID == "" {
		t.Error("expected member ID to be assigned")
	}
	if member.Name != "alice" {
		t.Errorf("expected name alice, got %s", member.Name)
	}
	if member.EzhilanID != "ezhilan-alice-1" {
		t.Errorf("expected ezhilan_id ezhilan-alice-1, got %s", member.EzhilanID)
	}
	if member.Role != RoleMember {
		t.Errorf("expected role member, got %s", member.Role)
	}
	if len(member.Skills) != 2 {
		t.Errorf("expected 2 skills, got %d", len(member.Skills))
	}
	if member.Status != "offline" {
		t.Errorf("expected status offline, got %s", member.Status)
	}
}

func TestManagerCreateWorkspace(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	member, _ := m.AddMember("bob", "ezhilan-bob-1", RoleMember, []string{"python"})

	_, err := m.CreateWorkspace(member.ID, "proj-1", filepath.Join(dir, "workspaces"))
	if err != nil {
		t.Fatalf("create workspace: %v", err)
	}

	// Verify workspace was created by retrieving it
	_, ok := m.GetWorkspaceByMember(member.ID)
	if !ok {
		t.Fatal("expected to find workspace for member")
	}
}

func TestManagerGetWorkspaceByMember(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	member, _ := m.AddMember("carol", "ezhilan-carol-1", RoleMember, nil)
	ws, _ := m.CreateWorkspace(member.ID, "proj-2", filepath.Join(dir, "workspaces"))

	foundWS, ok := m.GetWorkspaceByMember(member.ID)
	if !ok {
		t.Fatal("expected to find workspace for member")
	}
	if foundWS.ID != ws.ID {
		t.Errorf("expected workspace %s, got %s", ws.ID, foundWS.ID)
	}
}

func TestManagerCheckWritePermission(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	member, _ := m.AddMember("dave", "ezhilan-dave-1", RoleMember, nil)
	ws, _ := m.CreateWorkspace(member.ID, "proj-3", filepath.Join(dir, "workspaces"))

	// Writing inside workspace should be allowed
	check := m.CheckWritePermission(member.ID, ws.Path+"/file.go")
	if !check.Allowed {
		t.Errorf("expected write to be allowed inside workspace, got: %s", check.Reason)
	}

	// Writing outside workspace should be denied
	outsidePath := filepath.Join(dir, "outside.txt")
	check = m.CheckWritePermission(member.ID, outsidePath)
	if check.Allowed {
		t.Error("expected write outside workspace to be denied")
	}
	if check.Reason == "" {
		t.Error("expected denial reason")
	}
}

func TestManagerCheckReadPermission(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	member, _ := m.AddMember("eve", "ezhilan-eve-1", RoleMember, nil)
	ws, _ := m.CreateWorkspace(member.ID, "proj-4", filepath.Join(dir, "workspaces"))

	// Reading inside workspace should be allowed
	check := m.CheckReadPermission(member.ID, ws.Path+"/file.go")
	if !check.Allowed {
		t.Errorf("expected read to be allowed inside workspace, got: %s", check.Reason)
	}
}

func TestManagerUpdateMemberStatus(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	member, _ := m.AddMember("frank", "ezhilan-frank-1", RoleMember, nil)

	if err := m.UpdateMemberStatus(member.ID, "busy"); err != nil {
		t.Fatalf("update status: %v", err)
	}

	mem, ok := m.GetMember(member.ID)
	if !ok {
		t.Fatal("expected to find member")
	}
	if mem.Status != "busy" {
		t.Errorf("expected status busy, got %s", mem.Status)
	}
}

func TestManagerStats(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.AddMember("grace", "ezhilan-grace-1", RoleMember, nil)
	m.AddMember("heidi", "ezhilan-heidi-1", RoleMember, nil)

	stats := m.Stats()
	if stats.MemberCount != 2 {
		t.Errorf("expected 2 members, got %d", stats.MemberCount)
	}
	if stats.WorkspaceCount != 0 {
		t.Errorf("expected 0 workspaces, got %d", stats.WorkspaceCount)
	}
}

func TestManagerSaveLoad(t *testing.T) {
	dir := t.TempDir()
	m1 := NewManager(dir)

	member, _ := m1.AddMember("ivan", "ezhilan-ivan-1", RoleAdmin, []string{"go", "rust"})
	ws, _ := m1.CreateWorkspace(member.ID, "proj-5", filepath.Join(dir, "workspaces"))

	if err := m1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	m2 := NewManager(dir)
	if err := m2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	mem, ok := m2.GetMember(member.ID)
	if !ok {
		t.Error("expected member to persist after load")
	}
	if mem.Name != "ivan" {
		t.Errorf("expected name ivan, got %s", mem.Name)
	}

	foundWS, ok := m2.GetWorkspace(ws.ID)
	if !ok {
		t.Error("expected workspace to persist after load")
	}
	if foundWS.ProjectID != "proj-5" {
		t.Errorf("expected project_id proj-5, got %s", foundWS.ProjectID)
	}
}

func TestManagerAddAllowedPath(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	member, _ := m.AddMember("judy", "ezhilan-judy-1", RoleMember, nil)
	_, _ = m.CreateWorkspace(member.ID, "proj-6", filepath.Join(dir, "workspaces"))

	sharedPath := filepath.Join(dir, "shared")
	if err := m.AddAllowedPath(member.ID, sharedPath); err != nil {
		t.Fatalf("add allowed path: %v", err)
	}

	check := m.CheckWritePermission(member.ID, sharedPath+"/file.go")
	if !check.Allowed {
		t.Errorf("expected write to be allowed for added path, got: %s", check.Reason)
	}
}

func TestManagerGetAllMembersAndWorkspaces(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.AddMember("karl", "ezhilan-karl-1", RoleMember, nil)
	m.AddMember("lena", "ezhilan-lena-1", RoleMember, nil)

	members := m.GetAllMembers()
	if len(members) != 2 {
		t.Errorf("expected 2 members, got %d", len(members))
	}

	workspaces := m.GetAllWorkspaces()
	if len(workspaces) != 0 {
		t.Errorf("expected 0 workspaces, got %d", len(workspaces))
	}
}

var _ = time.Second
