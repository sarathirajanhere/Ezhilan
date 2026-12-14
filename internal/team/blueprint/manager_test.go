package blueprint

import (
	"testing"
	"time"
)

func TestManagerInitialize(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)

	err := bm.Initialize("proj-1", "Ezhilan Dashboard", "Team dashboard project", "microservices", "m-1", []string{"Go", "React", "PostgreSQL"})
	if err != nil {
		t.Fatalf("initialize: %v", err)
	}

	bp := bm.GetBlueprint()
	if bp.ID != "proj-1" {
		t.Errorf("expected project ID proj-1, got %s", bp.ID)
	}
	if bp.Name != "Ezhilan Dashboard" {
		t.Errorf("expected name Ezhilan Dashboard, got %s", bp.Name)
	}
	if bp.OwnerID != "m-1" {
		t.Errorf("expected owner m-1, got %s", bp.OwnerID)
	}
	if len(bp.TechStack) != 3 {
		t.Errorf("expected 3 tech stack items, got %d", len(bp.TechStack))
	}
	if len(bp.Members) != 1 || bp.Members[0] != "m-1" {
		t.Errorf("expected owner as first member")
	}
}

func TestManagerAddModule(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test Project", "desc", "monolith", "m-1", []string{"Go"})

	mod := &BlueprintModule{
		ID:             "mod-1",
		ProjectID:      "proj-1",
		Name:           "Auth Service",
		Type:           ModuleTypeBackend,
		Description:    "Handles user authentication",
		Path:           "/src/auth",
		Status:         ModuleUnassigned,
		Complexity:     3,
		EstimatedHours: 20,
		RequiredSkills: []string{"go", "jwt"},
	}

	if err := bm.AddModule(mod); err != nil {
		t.Fatalf("add module: %v", err)
	}

	found, ok := bm.GetModule("mod-1")
	if !ok {
		t.Fatal("expected to find module mod-1")
	}
	if found.Name != "Auth Service" {
		t.Errorf("expected name Auth Service, got %s", found.Name)
	}
	if found.Status != ModuleUnassigned {
		t.Errorf("expected status unassigned, got %s", found.Status)
	}
}

func TestManagerAddDuplicateModule(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test", "desc", "monolith", "m-1", nil)

	mod := &BlueprintModule{ID: "mod-1", ProjectID: "proj-1", Name: "Test", Type: ModuleTypeBackend}
	bm.AddModule(mod)

	err := bm.AddModule(mod)
	if err == nil {
		t.Error("expected error for duplicate module")
	}
}

func TestManagerGetAllModules(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test", "desc", "monolith", "m-1", nil)

	bm.AddModule(&BlueprintModule{ID: "mod-1", ProjectID: "proj-1", Name: "Z Module", Type: ModuleTypeBackend})
	bm.AddModule(&BlueprintModule{ID: "mod-2", ProjectID: "proj-1", Name: "A Module", Type: ModuleTypeFrontend})
	bm.AddModule(&BlueprintModule{ID: "mod-3", ProjectID: "proj-1", Name: "M Module", Type: ModuleTypeDatabase})

	modules := bm.GetAllModules()
	if len(modules) != 3 {
		t.Errorf("expected 3 modules, got %d", len(modules))
	}
	if modules[0].Name != "A Module" {
		t.Errorf("expected first module to be A Module (sorted), got %s", modules[0].Name)
	}
	if modules[2].Name != "Z Module" {
		t.Errorf("expected last module to be Z Module, got %s", modules[2].Name)
	}
}

func TestManagerAssignModule(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test", "desc", "monolith", "m-1", nil)
	bm.AddModule(&BlueprintModule{ID: "mod-1", ProjectID: "proj-1", Name: "Test Module", Type: ModuleTypeBackend})

	err := bm.AssignModule("mod-1", "m-2", "Alice", "ezhilan-alice")
	if err != nil {
		t.Fatalf("assign module: %v", err)
	}

	mod, ok := bm.GetModule("mod-1")
	if !ok {
		t.Fatal("expected to find module")
	}
	if mod.AssignedTo != "m-2" {
		t.Errorf("expected assigned_to m-2, got %s", mod.AssignedTo)
	}
	if mod.AssignedToName != "Alice" {
		t.Errorf("expected assigned_to_name Alice, got %s", mod.AssignedToName)
	}
	if mod.EzhilanID != "ezhilan-alice" {
		t.Errorf("expected ezhilan_id ezhilan-alice, got %s", mod.EzhilanID)
	}
	if mod.Status != ModuleClaimed {
		t.Errorf("expected status claimed, got %s", mod.Status)
	}
}

func TestManagerUpdateModuleStatus(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test", "desc", "monolith", "m-1", nil)
	bm.AddModule(&BlueprintModule{ID: "mod-1", ProjectID: "proj-1", Name: "Test", Type: ModuleTypeBackend})
	bm.AssignModule("mod-1", "m-2", "Alice", "ezhilan-alice")

	if err := bm.UpdateModuleStatus("mod-1", ModuleInProgress); err != nil {
		t.Fatalf("update status: %v", err)
	}

	mod, _ := bm.GetModule("mod-1")
	if mod.Status != ModuleInProgress {
		t.Errorf("expected status in_progress, got %s", mod.Status)
	}
}

func TestManagerGetModulesByStatus(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test", "desc", "monolith", "m-1", nil)

	bm.AddModule(&BlueprintModule{ID: "mod-1", ProjectID: "proj-1", Name: "A", Type: ModuleTypeBackend, Status: ModuleCompleted})
	bm.AddModule(&BlueprintModule{ID: "mod-2", ProjectID: "proj-1", Name: "B", Type: ModuleTypeBackend, Status: ModuleInProgress})
	bm.AddModule(&BlueprintModule{ID: "mod-3", ProjectID: "proj-1", Name: "C", Type: ModuleTypeBackend, Status: ModuleCompleted})

	completed := bm.GetModulesByStatus(ModuleCompleted)
	if len(completed) != 2 {
		t.Errorf("expected 2 completed modules, got %d", len(completed))
	}

	inProgress := bm.GetModulesByStatus(ModuleInProgress)
	if len(inProgress) != 1 {
		t.Errorf("expected 1 in-progress module, got %d", len(inProgress))
	}
}

func TestManagerGetModulesByMember(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test", "desc", "monolith", "m-1", nil)

	bm.AddModule(&BlueprintModule{ID: "mod-1", ProjectID: "proj-1", Name: "A", Type: ModuleTypeBackend})
	bm.AddModule(&BlueprintModule{ID: "mod-2", ProjectID: "proj-1", Name: "B", Type: ModuleTypeBackend})
	bm.AddModule(&BlueprintModule{ID: "mod-3", ProjectID: "proj-1", Name: "C", Type: ModuleTypeBackend})

	bm.AssignModule("mod-1", "m-2", "Alice", "ezh-a")
	bm.AssignModule("mod-2", "m-2", "Alice", "ezh-a")

	aliceModules := bm.GetModulesByMember("m-2")
	if len(aliceModules) != 2 {
		t.Errorf("expected 2 modules for Alice, got %d", len(aliceModules))
	}
}

func TestManagerAddMemberToProject(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test", "desc", "monolith", "m-1", nil)

	if err := bm.AddMemberToProject("m-2"); err != nil {
		t.Fatalf("add member: %v", err)
	}

	bp := bm.GetBlueprint()
	found := false
	for _, id := range bp.Members {
		if id == "m-2" {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected m-2 to be a project member")
	}

	// Adding again should not duplicate
	if err := bm.AddMemberToProject("m-2"); err != nil {
		t.Fatalf("add member again: %v", err)
	}
	bp = bm.GetBlueprint()
	count := 0
	for _, id := range bp.Members {
		if id == "m-2" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("expected m-2 to appear once, got %d times", count)
	}
}

func TestManagerProposeAndApproveChange(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test", "desc", "monolith", "m-1", nil)
	bm.AddModule(&BlueprintModule{ID: "mod-1", ProjectID: "proj-1", Name: "Test", Type: ModuleTypeBackend})

	change, err := bm.ProposeChange("proj-1", "m-2", "Alice", "change_assignment", "mod-1", "Assign mod-1 to Alice")
	if err != nil {
		t.Fatalf("propose change: %v", err)
	}
	if change.Status != "pending" {
		t.Errorf("expected status pending, got %s", change.Status)
	}

	if err := bm.ApproveChange(change.ID, "m-1"); err != nil {
		t.Fatalf("approve change: %v", err)
	}

	changes := bm.GetPendingChanges()
	if len(changes) != 0 {
		t.Errorf("expected 0 pending changes after approval, got %d", len(changes))
	}
}

func TestManagerRejectChange(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test", "desc", "monolith", "m-1", nil)

	change, _ := bm.ProposeChange("proj-1", "m-2", "Alice", "modify_module", "mod-1", "Change description")

	if err := bm.RejectChange(change.ID, "m-1"); err != nil {
		t.Fatalf("reject change: %v", err)
	}

	changes := bm.GetChanges()
	if len(changes) != 1 {
		t.Errorf("expected 1 change, got %d", len(changes))
	}
	if changes[0].Status != "rejected" {
		t.Errorf("expected status rejected, got %s", changes[0].Status)
	}
}

func TestManagerDependencies(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test", "desc", "monolith", "m-1", nil)

	bm.AddModule(&BlueprintModule{ID: "mod-1", ProjectID: "proj-1", Name: "Database", Type: ModuleTypeDatabase})
	bm.AddModule(&BlueprintModule{ID: "mod-2", ProjectID: "proj-1", Name: "API", Type: ModuleTypeBackend, Dependencies: []string{"mod-1"}})

	mod1, _ := bm.GetModule("mod-1")
	if len(mod1.Dependents) != 1 || mod1.Dependents[0] != "mod-2" {
		t.Errorf("expected mod-1 to have mod-2 as dependent, got %v", mod1.Dependents)
	}

	mod2, _ := bm.GetModule("mod-2")
	if len(mod2.Dependencies) != 1 || mod2.Dependencies[0] != "mod-1" {
		t.Errorf("expected mod-2 to have mod-1 as dependency, got %v", mod2.Dependencies)
	}
}

func TestManagerStats(t *testing.T) {
	dir := t.TempDir()
	bm := NewManager(dir)
	bm.Initialize("proj-1", "Test", "desc", "monolith", "m-1", nil)

	bm.AddModule(&BlueprintModule{ID: "mod-1", ProjectID: "proj-1", Name: "A", Type: ModuleTypeBackend, Status: ModuleCompleted})
	bm.AddModule(&BlueprintModule{ID: "mod-2", ProjectID: "proj-1", Name: "B", Type: ModuleTypeBackend, Status: ModuleInProgress})
	bm.AddModule(&BlueprintModule{ID: "mod-3", ProjectID: "proj-1", Name: "C", Type: ModuleTypeBackend, Status: ModuleUnassigned})

	bm.AddMemberToProject("m-2")

	bm.ProposeChange("proj-1", "m-2", "Alice", "modify_module", "mod-1", "test")

	stats := bm.Stats()
	if stats.ModuleCount != 3 {
		t.Errorf("expected 3 modules, got %d", stats.ModuleCount)
	}
	if stats.CompletedCount != 1 {
		t.Errorf("expected 1 completed, got %d", stats.CompletedCount)
	}
	if stats.InProgressCount != 1 {
		t.Errorf("expected 1 in-progress, got %d", stats.InProgressCount)
	}
	if stats.UnassignedCount != 1 {
		t.Errorf("expected 1 unassigned, got %d", stats.UnassignedCount)
	}
	if stats.MemberCount != 2 {
		t.Errorf("expected 2 members, got %d", stats.MemberCount)
	}
	if stats.PendingChanges != 1 {
		t.Errorf("expected 1 pending change, got %d", stats.PendingChanges)
	}
}

func TestManagerSaveLoad(t *testing.T) {
	dir := t.TempDir()
	bm1 := NewManager(dir)
	bm1.Initialize("proj-1", "Test Project", "desc", "monolith", "m-1", []string{"Go"})
	bm1.AddModule(&BlueprintModule{ID: "mod-1", ProjectID: "proj-1", Name: "Auth", Type: ModuleTypeBackend})
	bm1.AssignModule("mod-1", "m-2", "Alice", "ezh-alice")

	if err := bm1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	bm2 := NewManager(dir)
	if err := bm2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	bp := bm2.GetBlueprint()
	if bp.Name != "Test Project" {
		t.Errorf("expected name Test Project, got %s", bp.Name)
	}

	mod, ok := bm2.GetModule("mod-1")
	if !ok {
		t.Fatal("expected module mod-1 to persist")
	}
	if mod.AssignedTo != "m-2" {
		t.Errorf("expected assigned_to m-2, got %s", mod.AssignedTo)
	}
}

var _ = time.Second
