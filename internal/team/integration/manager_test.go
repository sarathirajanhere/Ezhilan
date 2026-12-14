package integration

import (
	"testing"
	"time"
)

func TestManagerDetectConflict(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	conflict, err := m.DetectConflict("proj-1", "mod-1", "mod-2", ConflictSignatureMismatch, "Function signature changed", "mod-1 returns string, mod-2 expects int", "Update mod-2 to accept string", ConflictHigh, "ct-1")
	if err != nil {
		t.Fatalf("detect conflict: %v", err)
	}
	if conflict.ID == "" {
		t.Error("expected conflict ID to be assigned")
	}
	if conflict.ModuleA != "mod-1" {
		t.Errorf("expected module_a mod-1, got %s", conflict.ModuleA)
	}
	if conflict.ModuleB != "mod-2" {
		t.Errorf("expected module_b mod-2, got %s", conflict.ModuleB)
	}
	if conflict.Type != ConflictSignatureMismatch {
		t.Errorf("expected type signature_mismatch, got %s", conflict.Type)
	}
	if conflict.Severity != ConflictHigh {
		t.Errorf("expected severity high, got %s", conflict.Severity)
	}
	if conflict.Status != "open" {
		t.Errorf("expected status open, got %s", conflict.Status)
	}
}

func TestManagerGetConflict(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	conflict, _ := m.DetectConflict("proj-1", "mod-1", "mod-2", ConflictSchemaDrift, "Schema changed", "details", "resolution", ConflictMedium, "")

	found, ok := m.GetConflict(conflict.ID)
	if !ok {
		t.Fatal("expected to find conflict")
	}
	if found.ID != conflict.ID {
		t.Errorf("expected conflict %s, got %s", conflict.ID, found.ID)
	}
}

func TestManagerGetAllConflicts(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.DetectConflict("proj-1", "mod-1", "mod-2", ConflictSignatureMismatch, "Conflict A", "details", "resolution", ConflictLow, "")
	m.DetectConflict("proj-1", "mod-2", "mod-3", ConflictBreakingChange, "Conflict B", "details", "resolution", ConflictCritical, "")
	m.DetectConflict("proj-1", "mod-1", "mod-3", ConflictNamingCollision, "Conflict C", "details", "resolution", ConflictMedium, "")

	conflicts := m.GetAllConflicts()
	if len(conflicts) != 3 {
		t.Errorf("expected 3 conflicts, got %d", len(conflicts))
	}
	// Should be sorted by detected_at (newest first)
	if conflicts[0].Description != "Conflict C" {
		t.Errorf("expected newest first, got %s", conflicts[0].Description)
	}
}

func TestManagerGetConflictsByModule(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.DetectConflict("proj-1", "mod-1", "mod-2", ConflictSignatureMismatch, "C1", "details", "resolution", ConflictLow, "")
	m.DetectConflict("proj-1", "mod-2", "mod-3", ConflictBreakingChange, "C2", "details", "resolution", ConflictHigh, "")
	m.DetectConflict("proj-1", "mod-3", "mod-4", ConflictNamingCollision, "C3", "details", "resolution", ConflictMedium, "")

	mod2Conflicts := m.GetConflictsByModule("mod-2")
	if len(mod2Conflicts) != 2 {
		t.Errorf("expected 2 conflicts for mod-2, got %d", len(mod2Conflicts))
	}

	mod4Conflicts := m.GetConflictsByModule("mod-4")
	if len(mod4Conflicts) != 1 {
		t.Errorf("expected 1 conflict for mod-4, got %d", len(mod4Conflicts))
	}
}

func TestManagerGetOpenConflicts(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.DetectConflict("proj-1", "mod-1", "mod-2", ConflictSignatureMismatch, "Low conflict", "details", "resolution", ConflictLow, "")
	m.DetectConflict("proj-1", "mod-2", "mod-3", ConflictBreakingChange, "Critical conflict", "details", "resolution", ConflictCritical, "")
	m.DetectConflict("proj-1", "mod-1", "mod-3", ConflictNamingCollision, "Medium conflict", "details", "resolution", ConflictMedium, "")

	open := m.GetOpenConflicts()
	if len(open) != 3 {
		t.Errorf("expected 3 open conflicts, got %d", len(open))
	}
	// Critical should be first
	if open[0].Description != "Critical conflict" {
		t.Errorf("expected critical conflict first, got %s", open[0].Description)
	}
}

func TestManagerResolveConflict(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	conflict, _ := m.DetectConflict("proj-1", "mod-1", "mod-2", ConflictSignatureMismatch, "Test conflict", "details", "resolution", ConflictHigh, "")

	if err := m.ResolveConflict(conflict.ID, "m-1", "Updated mod-2 to accept string"); err != nil {
		t.Fatalf("resolve conflict: %v", err)
	}

	conflict, ok := m.GetConflict(conflict.ID)
	if !ok {
		t.Fatal("expected to find conflict")
	}
	if conflict.Status != "resolved" {
		t.Errorf("expected status resolved, got %s", conflict.Status)
	}
	if conflict.ResolvedBy != "m-1" {
		t.Errorf("expected resolved_by m-1, got %s", conflict.ResolvedBy)
	}
	if conflict.Resolution != "Updated mod-2 to accept string" {
		t.Errorf("expected resolution, got %s", conflict.Resolution)
	}
	if conflict.ResolvedAt.IsZero() {
		t.Error("expected resolved_at to be set")
	}
}

func TestManagerIgnoreConflict(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	conflict, _ := m.DetectConflict("proj-1", "mod-1", "mod-2", ConflictSignatureMismatch, "Test conflict", "details", "resolution", ConflictLow, "")

	if err := m.IgnoreConflict(conflict.ID, "m-2"); err != nil {
		t.Fatalf("ignore conflict: %v", err)
	}

	conflict, ok := m.GetConflict(conflict.ID)
	if !ok {
		t.Fatal("expected to find conflict")
	}
	if conflict.Status != "ignored" {
		t.Errorf("expected status ignored, got %s", conflict.Status)
	}
}

func TestManagerCreateIntegrationTask(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	task, err := m.CreateIntegrationTask("proj-1", "Integrate Auth Module", "Integrate auth module with user service", []string{"mod-1", "mod-2"}, "http://example.com/webhook")
	if err != nil {
		t.Fatalf("create task: %v", err)
	}
	if task.ID == "" {
		t.Error("expected task ID to be assigned")
	}
	if task.Status != IntegrationPending {
		t.Errorf("expected status pending, got %s", task.Status)
	}
	if len(task.Modules) != 2 {
		t.Errorf("expected 2 modules, got %d", len(task.Modules))
	}
}

func TestManagerGetIntegrationTask(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	task, _ := m.CreateIntegrationTask("proj-1", "Test Task", "desc", []string{"mod-1"}, "")

	found, ok := m.GetIntegrationTask(task.ID)
	if !ok {
		t.Fatal("expected to find task")
	}
	if found.ID != task.ID {
		t.Errorf("expected task %s, got %s", task.ID, found.ID)
	}
}

func TestManagerGetAllIntegrationTasks(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.CreateIntegrationTask("proj-1", "Z Task", "desc", []string{"mod-1"}, "")
	m.CreateIntegrationTask("proj-1", "A Task", "desc", []string{"mod-2"}, "")
	m.CreateIntegrationTask("proj-1", "M Task", "desc", []string{"mod-3"}, "")

	tasks := m.GetAllIntegrationTasks()
	if len(tasks) != 3 {
		t.Errorf("expected 3 tasks, got %d", len(tasks))
	}
	if tasks[0].Name != "M Task" {
		t.Errorf("expected newest first, got %s", tasks[0].Name)
	}
}

func TestManagerGetIntegrationTasksByStatus(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.CreateIntegrationTask("proj-1", "Task 1", "desc", []string{"mod-1"}, "")
	m.CreateIntegrationTask("proj-1", "Task 2", "desc", []string{"mod-2"}, "")
	m.CreateIntegrationTask("proj-1", "Task 3", "desc", []string{"mod-3"}, "")

	pending := m.GetIntegrationTasksByStatus(IntegrationPending)
	if len(pending) != 3 {
		t.Errorf("expected 3 pending tasks, got %d", len(pending))
	}
}

func TestManagerStartIntegrationTask(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	task, _ := m.CreateIntegrationTask("proj-1", "Test Task", "desc", []string{"mod-1"}, "")

	if err := m.StartIntegrationTask(task.ID); err != nil {
		t.Fatalf("start task: %v", err)
	}

	task, ok := m.GetIntegrationTask(task.ID)
	if !ok {
		t.Fatal("expected to find task")
	}
	if task.Status != IntegrationInProgress {
		t.Errorf("expected status in_progress, got %s", task.Status)
	}
	if task.StartedAt == nil {
		t.Error("expected started_at to be set")
	}
}

func TestManagerCompleteIntegrationTask(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	task, _ := m.CreateIntegrationTask("proj-1", "Test Task", "desc", []string{"mod-1"}, "")
	m.StartIntegrationTask(task.ID)

	if err := m.CompleteIntegrationTask(task.ID, "Integration successful"); err != nil {
		t.Fatalf("complete task: %v", err)
	}

	task, ok := m.GetIntegrationTask(task.ID)
	if !ok {
		t.Fatal("expected to find task")
	}
	if task.Status != IntegrationCompleted {
		t.Errorf("expected status completed, got %s", task.Status)
	}
	if task.Result != "Integration successful" {
		t.Errorf("expected result 'Integration successful', got %s", task.Result)
	}
	if task.CompletedAt == nil {
		t.Error("expected completed_at to be set")
	}
}

func TestManagerFailIntegrationTask(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	task, _ := m.CreateIntegrationTask("proj-1", "Test Task", "desc", []string{"mod-1"}, "")

	if err := m.FailIntegrationTask(task.ID, "Build error"); err != nil {
		t.Fatalf("fail task: %v", err)
	}

	task, ok := m.GetIntegrationTask(task.ID)
	if !ok {
		t.Fatal("expected to find task")
	}
	if task.Status != IntegrationFailed {
		t.Errorf("expected status failed, got %s", task.Status)
	}
	if task.Error != "Build error" {
		t.Errorf("expected error 'Build error', got %s", task.Error)
	}
}

func TestManagerApproveIntegrationTask(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	task, _ := m.CreateIntegrationTask("proj-1", "Test Task", "desc", []string{"mod-1"}, "")

	if err := m.ApproveIntegrationTask(task.ID, "m-1"); err != nil {
		t.Fatalf("approve: %v", err)
	}

	task, ok := m.GetIntegrationTask(task.ID)
	if !ok {
		t.Fatal("expected to find task")
	}
	if task.ApprovedBy != "m-1" {
		t.Errorf("expected approved_by m-1, got %s", task.ApprovedBy)
	}
	if task.ApprovedAt.IsZero() {
		t.Error("expected approved_at to be set")
	}
}

func TestManagerCancelIntegrationTask(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	task, _ := m.CreateIntegrationTask("proj-1", "Test Task", "desc", []string{"mod-1"}, "")

	if err := m.CancelIntegrationTask(task.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	task, ok := m.GetIntegrationTask(task.ID)
	if !ok {
		t.Fatal("expected to find task")
	}
	if task.Status != IntegrationCancelled {
		t.Errorf("expected status cancelled, got %s", task.Status)
	}
}

func TestManagerLinkConflictToTask(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	conflict, _ := m.DetectConflict("proj-1", "mod-1", "mod-2", ConflictSignatureMismatch, "Test conflict", "details", "resolution", ConflictHigh, "")
	task, _ := m.CreateIntegrationTask("proj-1", "Integration Task", "desc", []string{"mod-1", "mod-2"}, "")

	if err := m.LinkConflictToTask(conflict.ID, task.ID); err != nil {
		t.Fatalf("link conflict: %v", err)
	}

	task, ok := m.GetIntegrationTask(task.ID)
	if !ok {
		t.Fatal("expected to find task")
	}
	found := false
	for _, cid := range task.Conflicts {
		if cid == conflict.ID {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected conflict to be linked to task")
	}
}

func TestManagerMarkConflictResolvedInTask(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	conflict, _ := m.DetectConflict("proj-1", "mod-1", "mod-2", ConflictSignatureMismatch, "Test conflict", "details", "resolution", ConflictHigh, "")
	task, _ := m.CreateIntegrationTask("proj-1", "Integration Task", "desc", []string{"mod-1", "mod-2"}, "")
	m.LinkConflictToTask(conflict.ID, task.ID)

	if err := m.MarkConflictResolvedInTask(conflict.ID, task.ID); err != nil {
		t.Fatalf("mark conflict resolved: %v", err)
	}

	task, ok := m.GetIntegrationTask(task.ID)
	if !ok {
		t.Fatal("expected to find task")
	}
	found := false
	for _, cid := range task.ResolvedConflicts {
		if cid == conflict.ID {
			found = true
			break
		}
	}
	if !found {
		t.Error("expected conflict to be in resolved_conflicts")
	}

	conflict, ok = m.GetConflict(conflict.ID)
	if !ok {
		t.Fatal("expected to find conflict")
	}
	if conflict.Status != "resolved" {
		t.Errorf("expected conflict status resolved, got %s", conflict.Status)
	}
}

func TestManagerStats(t *testing.T) {
	dir := t.TempDir()
	m := NewManager(dir)

	m.DetectConflict("proj-1", "mod-1", "mod-2", ConflictSignatureMismatch, "Open conflict", "details", "resolution", ConflictHigh, "")
	m.DetectConflict("proj-1", "mod-2", "mod-3", ConflictBreakingChange, "Resolved conflict", "details", "resolution", ConflictMedium, "")
	m.ResolveConflict("ic-2", "m-1", "Fixed")

	m.CreateIntegrationTask("proj-1", "Task 1", "desc", []string{"mod-1"}, "")
	m.CreateIntegrationTask("proj-1", "Task 2", "desc", []string{"mod-2"}, "")
	m.StartIntegrationTask("it-1")
	m.CompleteIntegrationTask("it-1", "Done")
	m.FailIntegrationTask("it-2", "Error")

	stats := m.Stats()
	if stats.ConflictCount != 2 {
		t.Errorf("expected 2 conflicts, got %d", stats.ConflictCount)
	}
	if stats.OpenConflictCount != 1 {
		t.Errorf("expected 1 open conflict, got %d", stats.OpenConflictCount)
	}
	if stats.ResolvedConflictCount != 1 {
		t.Errorf("expected 1 resolved conflict, got %d", stats.ResolvedConflictCount)
	}
	if stats.TaskCount != 2 {
		t.Errorf("expected 2 tasks, got %d", stats.TaskCount)
	}
	if stats.CompletedCount != 1 {
		t.Errorf("expected 1 completed task, got %d", stats.CompletedCount)
	}
	if stats.FailedCount != 1 {
		t.Errorf("expected 1 failed task, got %d", stats.FailedCount)
	}
}

func TestManagerSaveLoad(t *testing.T) {
	dir := t.TempDir()
	m1 := NewManager(dir)

	conflict, _ := m1.DetectConflict("proj-1", "mod-1", "mod-2", ConflictSignatureMismatch, "Persist conflict", "details", "resolution", ConflictHigh, "")
	m1.ResolveConflict(conflict.ID, "m-1", "Fixed it")

	task, _ := m1.CreateIntegrationTask("proj-1", "Persist Task", "desc", []string{"mod-1"}, "")

	if err := m1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	m2 := NewManager(dir)
	if err := m2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	conflict, ok := m2.GetConflict(conflict.ID)
	if !ok {
		t.Fatal("expected conflict to persist after load")
	}
	if conflict.Status != "resolved" {
		t.Errorf("expected status resolved, got %s", conflict.Status)
	}

	task, ok = m2.GetIntegrationTask(task.ID)
	if !ok {
		t.Fatal("expected task to persist after load")
	}
	if task.Name != "Persist Task" {
		t.Errorf("expected name Persist Task, got %s", task.Name)
	}
}

var _ = time.Second
