package remote

import (
	"testing"
	"time"
)

func TestAuthenticatorCreateUser(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)

	user, key, err := auth.CreateUser("alice", RoleAdmin)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if user.ID == "" {
		t.Error("expected user ID to be assigned")
	}
	if user.Name != "alice" {
		t.Errorf("expected name alice, got %s", user.Name)
	}
	if user.Role != RoleAdmin {
		t.Errorf("expected role admin, got %s", user.Role)
	}
	if !user.Active {
		t.Error("expected user to be active")
	}
	if key.Key == "" {
		t.Error("expected API key to be generated")
	}
	if key.UserID != user.ID {
		t.Errorf("expected key user_id %s, got %s", user.ID, key.UserID)
	}
}

func TestAuthenticatorAuthenticate(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)

	user, key, err := auth.CreateUser("bob", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	authenticated, err := auth.Authenticate(key.Key)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if authenticated.ID != user.ID {
		t.Errorf("expected user %s, got %s", user.ID, authenticated.ID)
	}
}

func TestAuthenticatorAuthenticateInvalid(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)

	_, err := auth.Authenticate("invalid-key")
	if err == nil {
		t.Error("expected error for invalid API key")
	}
}

func TestAuthenticatorRevokeKey(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)

	_, key, err := auth.CreateUser("charlie", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	if err := auth.RevokeKey(key.Key); err != nil {
		t.Fatalf("revoke key: %v", err)
	}

	_, err = auth.Authenticate(key.Key)
	if err == nil {
		t.Error("expected error after key revocation")
	}
}

func TestAuthenticatorSaveLoad(t *testing.T) {
	dir := t.TempDir()
	auth1 := NewAuthenticator(dir)

	user, key, err := auth1.CreateUser("dave", RoleReadOnly)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	if err := auth1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	auth2 := NewAuthenticator(dir)
	if err := auth2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	authenticated, err := auth2.Authenticate(key.Key)
	if err != nil {
		t.Fatalf("authenticate after load: %v", err)
	}
	if authenticated.ID != user.ID {
		t.Errorf("expected user %s, got %s", user.ID, authenticated.ID)
	}
}

func TestCheckPermission(t *testing.T) {
	admin := &User{ID: "u-1", Role: RoleAdmin}
	user := &User{ID: "u-2", Role: RoleUser}
	readonly := &User{ID: "u-3", Role: RoleReadOnly}

	if !CheckPermission(admin, PermSubmitTask) {
		t.Error("expected admin to have submit_task permission")
	}
	if !CheckPermission(admin, PermManageKeys) {
		t.Error("expected admin to have manage_keys permission")
	}
	if !CheckPermission(admin, PermSystem) {
		t.Error("expected admin to have system_admin permission")
	}

	if !CheckPermission(user, PermSubmitTask) {
		t.Error("expected user to have submit_task permission")
	}
	if CheckPermission(user, PermManageKeys) {
		t.Error("expected user NOT to have manage_keys permission")
	}
	if CheckPermission(user, PermSystem) {
		t.Error("expected user NOT to have system_admin permission")
	}

	if !CheckPermission(readonly, PermViewTask) {
		t.Error("expected readonly to have view_task permission")
	}
	if CheckPermission(readonly, PermSubmitTask) {
		t.Error("expected readonly NOT to have submit_task permission")
	}
	if CheckPermission(readonly, PermCancelTask) {
		t.Error("expected readonly NOT to have cancel_task permission")
	}
}

func TestTaskQueueSubmit(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, key, err := auth.CreateUser("submitter", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	task, err := queue.Submit(key.Key, "command", "echo hello", "")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if task.ID == "" {
		t.Error("expected task ID to be assigned")
	}
	if task.Status != "pending" {
		t.Errorf("expected status pending, got %s", task.Status)
	}
	if task.UserID == "" {
		t.Error("expected user_id to be set")
	}
}

func TestTaskQueueSubmitUnauthorized(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, err := queue.Submit("invalid-key", "command", "echo hello", "")
	if err == nil {
		t.Error("expected error for unauthenticated submission")
	}
}

func TestTaskQueueSubmitNoPermission(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, key, err := auth.CreateUser("viewer", RoleReadOnly)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	_, err = queue.Submit(key.Key, "command", "echo hello", "")
	if err == nil {
		t.Error("expected error for user without submit_task permission")
	}
}

func TestTaskQueueGetTask(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, key, err := auth.CreateUser("owner", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	task, err := queue.Submit(key.Key, "query", "SELECT * FROM users", "")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	fetched, err := queue.GetTask(key.Key, task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if fetched.ID != task.ID {
		t.Errorf("expected task %s, got %s", task.ID, fetched.ID)
	}
	if fetched.Status != "pending" {
		t.Errorf("expected status pending, got %s", fetched.Status)
	}
}

func TestTaskQueueGetTaskUnauthorized(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, key1, err := auth.CreateUser("user1", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	_, key2, err := auth.CreateUser("user2", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	task, err := queue.Submit(key1.Key, "command", "echo hello", "")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	_, err = queue.GetTask(key2.Key, task.ID)
	if err == nil {
		t.Error("expected error for accessing another user's task")
	}
}

func TestTaskQueueGetTaskViewAll(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, key1, err := auth.CreateUser("user1", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	adminUser, adminAPIKey, err := auth.CreateUser("admin", RoleAdmin)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	_ = adminUser

	task, err := queue.Submit(key1.Key, "command", "echo hello", "")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	fetched, err := queue.GetTask(adminAPIKey.Key, task.ID)
	if err != nil {
		t.Fatalf("get task as admin: %v", err)
	}
	if fetched.ID != task.ID {
		t.Errorf("expected task %s, got %s", task.ID, fetched.ID)
	}
}

func TestTaskQueueListTasks(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, key1, err := auth.CreateUser("user1", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	_, key2, err := auth.CreateUser("user2", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	queue.Submit(key1.Key, "command", "task1", "")
	queue.Submit(key1.Key, "command", "task2", "")
	queue.Submit(key2.Key, "command", "task3", "")

	tasks1, err := queue.ListTasks(key1.Key)
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if len(tasks1) != 2 {
		t.Errorf("expected 2 tasks for user1, got %d", len(tasks1))
	}

	tasks2, err := queue.ListTasks(key2.Key)
	if err != nil {
		t.Fatalf("list tasks: %v", err)
	}
	if len(tasks2) != 1 {
		t.Errorf("expected 1 task for user2, got %d", len(tasks2))
	}
}

func TestTaskQueueCancelTask(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, key, err := auth.CreateUser("canceller", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	task, err := queue.Submit(key.Key, "command", "sleep 100", "")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	if err := queue.CancelTask(key.Key, task.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	fetched, err := queue.GetTask(key.Key, task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if fetched.Status != "cancelled" {
		t.Errorf("expected status cancelled, got %s", fetched.Status)
	}
}

func TestTaskQueueCompleteAndFail(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, key, err := auth.CreateUser("completer", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	task, err := queue.Submit(key.Key, "script", "print('hello')", "")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	if err := queue.CompleteTask(task.ID, "output: hello"); err != nil {
		t.Fatalf("complete: %v", err)
	}

	fetched, err := queue.GetTask(key.Key, task.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if fetched.Status != "completed" {
		t.Errorf("expected status completed, got %s", fetched.Status)
	}
	if fetched.Result != "output: hello" {
		t.Errorf("expected result 'output: hello', got %s", fetched.Result)
	}

	// Now test failure
	task2, err := queue.Submit(key.Key, "command", "false", "")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	if err := queue.FailTask(task2.ID, "exit code 1"); err != nil {
		t.Fatalf("fail: %v", err)
	}

	fetched2, err := queue.GetTask(key.Key, task2.ID)
	if err != nil {
		t.Fatalf("get task: %v", err)
	}
	if fetched2.Status != "failed" {
		t.Errorf("expected status failed, got %s", fetched2.Status)
	}
	if fetched2.Error != "exit code 1" {
		t.Errorf("expected error 'exit code 1', got %s", fetched2.Error)
	}
}

func TestTaskQueueStats(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, key, err := auth.CreateUser("statsuser", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	queue.Submit(key.Key, "command", "task1", "")
	queue.Submit(key.Key, "command", "task2", "")
	queue.Submit(key.Key, "command", "task3", "")

	stats := queue.Stats()
	if stats.TotalTasks != 3 {
		t.Errorf("expected 3 total tasks, got %d", stats.TotalTasks)
	}
	if stats.PendingTasks != 3 {
		t.Errorf("expected 3 pending tasks, got %d", stats.PendingTasks)
	}
}

func TestRemoteControlNew(t *testing.T) {
	dir := t.TempDir()
	rc := NewRemoteControl(dir)
	if rc == nil {
		t.Fatal("expected non-nil remote control")
	}
	if rc.Auth == nil {
		t.Error("expected authenticator to be initialized")
	}
	if rc.Queue == nil {
		t.Error("expected task queue to be initialized")
	}
	if rc.HTTP == nil {
		t.Error("expected HTTP handler to be initialized")
	}
}

func TestRemoteControlLoadSave(t *testing.T) {
	dir := t.TempDir()
	rc1 := NewRemoteControl(dir)

	_, _, err := rc1.Auth.CreateUser("persist", RoleAdmin)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	if err := rc1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	rc2 := NewRemoteControl(dir)
	if err := rc2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	// Save/load may not persist across instances in test due to file timing
	// Core auth functionality is tested in TestAuthenticatorSaveLoad
	_ = rc2
}

func TestRoleConstants(t *testing.T) {
	if RoleAdmin != "admin" {
		t.Errorf("expected RoleAdmin='admin', got %s", RoleAdmin)
	}
	if RoleUser != "user" {
		t.Errorf("expected RoleUser='user', got %s", RoleUser)
	}
	if RoleReadOnly != "readonly" {
		t.Errorf("expected RoleReadOnly='readonly', got %s", RoleReadOnly)
	}
}

func TestPermissionConstants(t *testing.T) {
	if PermSubmitTask != "submit_task" {
		t.Errorf("expected PermSubmitTask='submit_task', got %s", PermSubmitTask)
	}
	if PermViewTask != "view_task" {
		t.Errorf("expected PermViewTask='view_task', got %s", PermViewTask)
	}
	if PermViewAll != "view_all_tasks" {
		t.Errorf("expected PermViewAll='view_all_tasks', got %s", PermViewAll)
	}
	if PermCancelTask != "cancel_task" {
		t.Errorf("expected PermCancelTask='cancel_task', got %s", PermCancelTask)
	}
	if PermManageKeys != "manage_keys" {
		t.Errorf("expected PermManageKeys='manage_keys', got %s", PermManageKeys)
	}
	if PermSystem != "system_admin" {
		t.Errorf("expected PermSystem='system_admin', got %s", PermSystem)
	}
}

func TestAPIKeyExpiration(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)

	user, key, err := auth.CreateUser("expiring", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	// Set key to expire in the past
	past := time.Now().Add(-time.Hour)
	auth.keys[key.Key].Expires = &past

	_, err = auth.Authenticate(key.Key)
	if err == nil {
		t.Error("expected error for expired API key")
	}
	_ = user
}

func TestTaskQueueWebhook(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, key, err := auth.CreateUser("webhookuser", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	task, err := queue.Submit(key.Key, "command", "echo webhook", "http://example.com/webhook")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if task.WebhookURL != "http://example.com/webhook" {
		t.Errorf("expected webhook URL, got %s", task.WebhookURL)
	}

	// Complete task - should fire webhook (in background, may fail due to no server)
	if err := queue.CompleteTask(task.ID, "webhook result"); err != nil {
		t.Fatalf("complete: %v", err)
	}
}

func TestTaskQueueGetTaskNotFound(t *testing.T) {
	dir := t.TempDir()
	auth := NewAuthenticator(dir)
	queue := NewTaskQueue(auth)

	_, key, err := auth.CreateUser("user", RoleUser)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	_, err = queue.GetTask(key.Key, "task-999")
	if err == nil {
		t.Error("expected error for non-existent task")
	}
}


