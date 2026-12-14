package integration

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"ezhilan/internal/agent"
	"ezhilan/internal/checkpoint"
	"ezhilan/internal/session"
	"ezhilan/internal/shell"
)

// TestMultiAgentConcurrency spawns many subagents concurrently to stress-test
// the agent manager, shell persistence, checkpoint manager, and session manager.
func TestMultiAgentConcurrency(t *testing.T) {
	tmpDir := t.TempDir()
	ezhDir := filepath.Join(tmpDir, ".ezhilan")

	// Initialize managers
	agentMgr := agent.NewManager()
	ckptMgr := checkpoint.NewManager(ezhDir)
	shellMgr := shell.NewManager()
	sess := session.NewRandom(tmpDir)

	const agentCount = 20
	var wg sync.WaitGroup
	errors := make(chan error, agentCount)

	// Spawn agents concurrently
	for i := 0; i < agentCount; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()

			// Spawn subagent
			name := fmt.Sprintf("agent-%d", idx)
			a, err := agentMgr.Spawn(agent.Config{Name: name, ParentID: sess.ID, MaxTokens: 30000})
			if err != nil {
				errors <- fmt.Errorf("agent %d spawn: %w", idx, err)
				return
			}

			// Add messages to the subagent context
			for j := 0; j < 5; j++ {
				err := agentMgr.AddMessage(a.ID, "user", fmt.Sprintf("message %d from agent %d", j, idx))
				if err != nil {
					errors <- fmt.Errorf("agent %d add message %d: %w", idx, j, err)
					return
				}
				err = agentMgr.AddMessage(a.ID, "assistant", fmt.Sprintf("response %d from agent %d", j, idx))
				if err != nil {
					errors <- fmt.Errorf("agent %d add response %d: %w", idx, j, err)
					return
				}
			}

			// Increment tool calls
			for j := 0; j < 3; j++ {
				if err := agentMgr.IncrementToolCalls(a.ID); err != nil {
					errors <- fmt.Errorf("agent %d increment tool calls: %w", idx, err)
					return
				}
			}

			// Set checkpoint
			if err := agentMgr.SetCheckpoint(a.ID, fmt.Sprintf("agent %d completed phase 1", idx)); err != nil {
				errors <- fmt.Errorf("agent %d set checkpoint: %w", idx, err)
				return
			}

			// Each agent gets its OWN persistent shell session (sessions are sequential)
			sh, err := shellMgr.GetOrCreate(fmt.Sprintf("agent-shell-%d", idx))
			if err != nil {
				errors <- fmt.Errorf("agent %d shell create: %w", idx, err)
				return
			}
			out, err := sh.Exec(fmt.Sprintf("echo agent-%d-done", idx))
			if err != nil {
				errors <- fmt.Errorf("agent %d shell exec: %w", idx, err)
				return
			}
			if !strings.Contains(out, fmt.Sprintf("agent-%d-done", idx)) {
				errors <- fmt.Errorf("agent %d shell output mismatch: %q", idx, out)
				return
			}

			// Create checkpoint for file write
			testFile := filepath.Join(tmpDir, fmt.Sprintf("agent-%d-file.txt", idx))
			if err := os.WriteFile(testFile, []byte(fmt.Sprintf("content from agent %d", idx)), 0o644); err != nil {
				errors <- fmt.Errorf("agent %d write file: %w", idx, err)
				return
			}
			if _, err := ckptMgr.Create(map[string]string{testFile: fmt.Sprintf("content from agent %d", idx)}, fmt.Sprintf("agent %d checkpoint", idx)); err != nil {
				errors <- fmt.Errorf("agent %d checkpoint create: %w", idx, err)
				return
			}

			// Save session
			sess.Append(session.Turn{
				ID:        fmt.Sprintf("turn-%d", idx),
				Prompt:    fmt.Sprintf("agent %d task", idx),
				Response:  fmt.Sprintf("agent %d completed", idx),
			})
			if err := sess.Save(ezhDir); err != nil {
				errors <- fmt.Errorf("agent %d session save: %w", idx, err)
				return
			}
		}(i)
	}

	wg.Wait()
	close(errors)

	for err := range errors {
		t.Error(err)
	}

	// Verify all agents exist
	agents := agentMgr.List()
	if len(agents) != agentCount {
		t.Fatalf("expected %d agents, got %d", agentCount, len(agents))
	}

	// Verify checkpoint count
	cps, err := ckptMgr.List()
	if err != nil {
		t.Fatalf("checkpoint list: %v", err)
	}
	if len(cps) != agentCount {
		t.Fatalf("expected %d checkpoints, got %d", agentCount, len(cps))
	}

	// Verify session has all turns
	if len(sess.Transcript) != agentCount {
		t.Fatalf("expected %d session turns, got %d", agentCount, len(sess.Transcript))
	}

	t.Logf("PASS: %d concurrent agents completed successfully", agentCount)
}

// TestCheckpointUndoWithAgents verifies /undo restores files correctly with multiple agents.
func TestCheckpointUndoWithAgents(t *testing.T) {
	tmpDir := t.TempDir()
	ezhDir := filepath.Join(tmpDir, ".ezhilan")
	ckptMgr := checkpoint.NewManager(ezhDir)

	// Create files and checkpoints for multiple agents
	for i := 0; i < 5; i++ {
		file := filepath.Join(tmpDir, fmt.Sprintf("undo-test-%d.txt", i))
		content := fmt.Sprintf("original content %d", i)
		os.WriteFile(file, []byte(content), 0o644)
		ckptMgr.Create(map[string]string{file: content}, fmt.Sprintf("agent %d checkpoint", i))
	}

	// Modify all files
	for i := 0; i < 5; i++ {
		file := filepath.Join(tmpDir, fmt.Sprintf("undo-test-%d.txt", i))
		os.WriteFile(file, []byte("MODIFIED"), 0o644)
	}

	// Restore the most recent checkpoint (agent 4)
	cps, _ := ckptMgr.List()
	restored, _ := ckptMgr.Restore(cps[0].ID)
	if restored[filepath.Join(tmpDir, "undo-test-4.txt")] != "original content 4" {
		t.Fatal("checkpoint restore failed for agent 4")
	}

	// Verify file on disk
	b, _ := os.ReadFile(filepath.Join(tmpDir, "undo-test-4.txt"))
	if string(b) != "original content 4" {
		t.Fatal("file on disk not restored correctly")
	}

	t.Log("PASS: checkpoint/undo works with multiple agents")
}

// TestShellPersistenceUnderConcurrency verifies shell cwd/env persist across concurrent calls.
func TestShellPersistenceUnderConcurrency(t *testing.T) {
	mgr := shell.NewManager()
	defer mgr.Close()

	const sessionCount = 10
	var wg sync.WaitGroup
	errors := make(chan error, sessionCount)

	for i := 0; i < sessionCount; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sh, err := mgr.GetOrCreate(fmt.Sprintf("shell-%d", idx))
			if err != nil {
				errors <- fmt.Errorf("shell %d create: %w", idx, err)
				return
			}
			// cd to a unique dir
			dir := filepath.Join(t.TempDir(), fmt.Sprintf("dir-%d", idx))
			os.MkdirAll(dir, 0o755)
			if _, err := sh.Exec("cd " + dir); err != nil {
				errors <- fmt.Errorf("shell %d cd: %w", idx, err)
				return
			}
			// Verify cwd persists
			out, err := sh.Exec("pwd")
			if err != nil {
				errors <- fmt.Errorf("shell %d pwd: %w", idx, err)
				return
			}
			if !strings.Contains(out, dir) {
				errors <- fmt.Errorf("shell %d cwd mismatch: expected %s, got %q", idx, dir, out)
				return
			}
			// Set env var
			if _, err := sh.Exec("export EZ_VAR_" + fmt.Sprintf("%d", idx) + "=value-" + fmt.Sprintf("%d", idx)); err != nil {
				errors <- fmt.Errorf("shell %d export: %w", idx, err)
				return
			}
			out, err = sh.Exec("echo $EZ_VAR_" + fmt.Sprintf("%d", idx))
			if err != nil {
				errors <- fmt.Errorf("shell %d echo: %w", idx, err)
				return
			}
			if !strings.Contains(out, "value-"+fmt.Sprintf("%d", idx)) {
				errors <- fmt.Errorf("shell %d env mismatch: got %q", idx, out)
				return
			}
		}(i)
	}

	wg.Wait()
	close(errors)

	for err := range errors {
		t.Error(err)
	}

	t.Logf("PASS: %d concurrent shell sessions persisted cwd/env correctly", sessionCount)
}
