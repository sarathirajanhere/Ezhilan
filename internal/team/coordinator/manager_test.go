package coordinator

import (
	"testing"
	"time"
)

func TestCoordinatorInitializeProject(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)

	if err := c.InitializeProject("proj-1", "Ezhilan Dashboard"); err != nil {
		t.Fatalf("initialize: %v", err)
	}

	state := c.GetProjectState()
	if state.ProjectID != "proj-1" {
		t.Errorf("expected project ID proj-1, got %s", state.ProjectID)
	}
	if state.ProjectName != "Ezhilan Dashboard" {
		t.Errorf("expected name Ezhilan Dashboard, got %s", state.ProjectName)
	}
	if state.Phase != PhasePlanning {
		t.Errorf("expected phase planning, got %s", state.Phase)
	}
}

func TestCoordinatorAddModule(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")

	if err := c.AddModuleToIntegration("mod-1", "Auth Service", []string{}); err != nil {
		t.Fatalf("add module: %v", err)
	}

	mod, ok := c.GetModuleStatus("mod-1")
	if !ok {
		t.Fatal("expected to find module")
	}
	if mod.ModuleName != "Auth Service" {
		t.Errorf("expected name Auth Service, got %s", mod.ModuleName)
	}
	if mod.Status != "not_started" {
		t.Errorf("expected status not_started, got %s", mod.Status)
	}
	if mod.IntegrationStatus != "not_integrated" {
		t.Errorf("expected integration_status not_integrated, got %s", mod.IntegrationStatus)
	}
}

func TestCoordinatorAddDuplicateModule(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")

	c.AddModuleToIntegration("mod-1", "Auth Service", []string{})

	if err := c.AddModuleToIntegration("mod-1", "Auth Service", []string{}); err == nil {
		t.Error("expected error for duplicate module")
	}
}

func TestCoordinatorUpdateModuleStatus(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")
	c.AddModuleToIntegration("mod-1", "Auth Service", []string{})

	if err := c.ModuleStarted("mod-1"); err != nil {
		t.Fatalf("start module: %v", err)
	}

	mod, ok := c.GetModuleStatus("mod-1")
	if !ok {
		t.Fatal("expected to find module")
	}
	if mod.Status != "in_progress" {
		t.Errorf("expected status in_progress, got %s", mod.Status)
	}

	if err := c.ModuleCompleted("mod-1"); err != nil {
		t.Fatalf("complete module: %v", err)
	}

	mod, ok = c.GetModuleStatus("mod-1")
	if !ok {
		t.Fatal("expected to find module")
	}
	if mod.Status != "completed" {
		t.Errorf("expected status completed, got %s", mod.Status)
	}
}

func TestCoordinatorUpdateIntegrationStatus(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")
	c.AddModuleToIntegration("mod-1", "Auth Service", []string{})

	if err := c.UpdateIntegrationStatus("mod-1", "partially_integrated", "API connected but DB pending"); err != nil {
		t.Fatalf("update integration: %v", err)
	}

	mod, ok := c.GetModuleStatus("mod-1")
	if !ok {
		t.Fatal("expected to find module")
	}
	if mod.IntegrationStatus != "partially_integrated" {
		t.Errorf("expected integration_status partially_integrated, got %s", mod.IntegrationStatus)
	}
	if mod.IntegrationNotes != "API connected but DB pending" {
		t.Errorf("expected notes, got %s", mod.IntegrationNotes)
	}
}

func TestCoordinatorModuleBlocked(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")
	c.AddModuleToIntegration("mod-1", "Auth Service", []string{})

	if err := c.ModuleBlocked("mod-1"); err != nil {
		t.Fatalf("block module: %v", err)
	}

	mod, ok := c.GetModuleStatus("mod-1")
	if !ok {
		t.Fatal("expected to find module")
	}
	if mod.Status != "blocked" {
		t.Errorf("expected status blocked, got %s", mod.Status)
	}
}

func TestCoordinatorRegisterAndResolveConflict(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")

	if err := c.RegisterConflict("ic-1"); err != nil {
		t.Fatalf("register: %v", err)
	}

	state := c.GetProjectState()
	if state.ActiveConflicts != 1 {
		t.Errorf("expected 1 active conflict, got %d", state.ActiveConflicts)
	}

	if err := c.ResolveConflict("ic-1"); err != nil {
		t.Fatalf("resolve: %v", err)
	}

	state = c.GetProjectState()
	if state.ActiveConflicts != 0 {
		t.Errorf("expected 0 active conflicts, got %d", state.ActiveConflicts)
	}
	if state.ResolvedConflicts != 1 {
		t.Errorf("expected 1 resolved conflict, got %d", state.ResolvedConflicts)
	}
}

func TestCoordinatorTaskApprovedAndCompleted(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")

	if err := c.TaskApproved("it-1"); err != nil {
		t.Fatalf("approve: %v", err)
	}

	if err := c.TaskCompleted("it-1"); err != nil {
		t.Fatalf("complete: %v", err)
	}

	state := c.GetProjectState()
	if state.CompletedTasks != 1 {
		t.Errorf("expected 1 completed task, got %d", state.CompletedTasks)
	}
}

func TestCoordinatorAdvancePhase(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")

	if err := c.AdvancePhase(PhaseDevelopment); err != nil {
		t.Fatalf("advance: %v", err)
	}

	state := c.GetProjectState()
	if state.Phase != PhaseDevelopment {
		t.Errorf("expected phase development, got %s", state.Phase)
	}

	if err := c.AdvancePhase(PhaseIntegration); err != nil {
		t.Fatalf("advance: %v", err)
	}

	state = c.GetProjectState()
	if state.Phase != PhaseIntegration {
		t.Errorf("expected phase integration, got %s", state.Phase)
	}
}

func TestCoordinatorIsIntegrationComplete(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")

	// Not complete because phase is planning
	if c.IsIntegrationComplete() {
		t.Error("expected not complete (phase is planning)")
	}

	// Add a module and complete it
	c.AddModuleToIntegration("mod-1", "Auth Service", []string{})
	c.ModuleCompleted("mod-1")
	c.UpdateIntegrationStatus("mod-1", "fully_integrated", "")

	// Still not complete because phase isn't complete
	if c.IsIntegrationComplete() {
		t.Error("expected not complete (phase not complete)")
	}

	// Advance to complete phase
	c.AdvancePhase(PhaseComplete)

	if !c.IsIntegrationComplete() {
		t.Error("expected complete (all modules integrated, phase is complete)")
	}
}

func TestCoordinatorGetBlockedModules(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")

	c.AddModuleToIntegration("mod-1", "Auth Service", []string{})
	c.AddModuleToIntegration("mod-2", "API", []string{})
	c.AddModuleToIntegration("mod-3", "DB", []string{})

	c.ModuleBlocked("mod-2")

	blocked := c.GetBlockedModules()
	if len(blocked) != 1 {
		t.Errorf("expected 1 blocked module, got %d", len(blocked))
	}
	if blocked[0].ModuleID != "mod-2" {
		t.Errorf("expected blocked module mod-2, got %s", blocked[0].ModuleID)
	}
}

func TestCoordinatorGetModulesNotStarted(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")

	c.AddModuleToIntegration("mod-1", "Auth Service", []string{})
	c.AddModuleToIntegration("mod-2", "API", []string{})
	c.AddModuleToIntegration("mod-3", "DB", []string{})

	c.ModuleStarted("mod-1")
	c.ModuleCompleted("mod-2")

	notStarted := c.GetModulesNotStarted()
	if len(notStarted) != 1 {
		t.Errorf("expected 1 not started module, got %d", len(notStarted))
	}
	if notStarted[0].ModuleID != "mod-3" {
		t.Errorf("expected not started module mod-3, got %s", notStarted[0].ModuleID)
	}
}

func TestCoordinatorGetEvents(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")

	c.AddModuleToIntegration("mod-1", "Auth Service", []string{})
	c.ModuleStarted("mod-1")

	events := c.GetEvents()
	if len(events) < 2 {
		t.Errorf("expected at least 2 events, got %d", len(events))
	}
}

func TestCoordinatorGetRecentEvents(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test")

	c.AddModuleToIntegration("mod-1", "Auth Service", []string{})
	c.ModuleStarted("mod-1")
	c.ModuleCompleted("mod-1")

	events := c.GetRecentEvents(2)
	if len(events) != 2 {
		t.Errorf("expected 2 recent events, got %d", len(events))
	}
}

func TestCoordinatorStats(t *testing.T) {
	dir := t.TempDir()
	c := NewCoordinator(dir)
	c.InitializeProject("proj-1", "Test Project")

	c.AddModuleToIntegration("mod-1", "Auth Service", []string{})
	c.AddModuleToIntegration("mod-2", "API", []string{})
	c.AddModuleToIntegration("mod-3", "DB", []string{})

	c.ModuleStarted("mod-1")
	c.ModuleCompleted("mod-2")
	c.ModuleBlocked("mod-3")
	c.UpdateIntegrationStatus("mod-2", "fully_integrated", "")

	c.RegisterConflict("ic-1")
	c.ResolveConflict("ic-1")

	stats := c.Stats()
	if stats.ProjectID != "proj-1" {
		t.Errorf("expected project ID proj-1, got %s", stats.ProjectID)
	}
	if stats.ModuleCount != 3 {
		t.Errorf("expected 3 modules, got %d", stats.ModuleCount)
	}
	if stats.CompletedModules != 1 {
		t.Errorf("expected 1 completed module, got %d", stats.CompletedModules)
	}
	if stats.IntegratedModules != 1 {
		t.Errorf("expected 1 integrated module, got %d", stats.IntegratedModules)
	}
	if stats.BlockedModules != 1 {
		t.Errorf("expected 1 blocked module, got %d", stats.BlockedModules)
	}
	if stats.ActiveConflicts != 0 {
		t.Errorf("expected 0 active conflicts, got %d", stats.ActiveConflicts)
	}
	if stats.ResolvedConflicts != 1 {
		t.Errorf("expected 1 resolved conflict, got %d", stats.ResolvedConflicts)
	}
}

func TestCoordinatorSaveLoad(t *testing.T) {
	dir := t.TempDir()
	c1 := NewCoordinator(dir)
	c1.InitializeProject("proj-1", "Persist Project")
	c1.AddModuleToIntegration("mod-1", "Auth Service", []string{})
	c1.ModuleCompleted("mod-1")
	c1.UpdateIntegrationStatus("mod-1", "fully_integrated", "")
	c1.RegisterConflict("ic-1")
	c1.ResolveConflict("ic-1")

	if err := c1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	c2 := NewCoordinator(dir)
	if err := c2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	state := c2.GetProjectState()
	if state.ProjectName != "Persist Project" {
		t.Errorf("expected name Persist Project, got %s", state.ProjectName)
	}

	mod, ok := c2.GetModuleStatus("mod-1")
	if !ok {
		t.Fatal("expected module mod-1 to persist")
	}
	if mod.Status != "completed" {
		t.Errorf("expected status completed, got %s", mod.Status)
	}
	if mod.IntegrationStatus != "fully_integrated" {
		t.Errorf("expected integration_status fully_integrated, got %s", mod.IntegrationStatus)
	}

	state = c2.GetProjectState()
	if state.ActiveConflicts != 0 {
		t.Errorf("expected 0 active conflicts, got %d", state.ActiveConflicts)
	}
	if state.ResolvedConflicts != 1 {
		t.Errorf("expected 1 resolved conflict, got %d", state.ResolvedConflicts)
	}
}

var _ = time.Second
