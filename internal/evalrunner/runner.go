package evalrunner

import (
	"context"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"ezhilan/internal/providers"
	"ezhilan/internal/shell"
	"ezhilan/internal/tools"
)

// Config holds the configuration for an eval run.
type Config struct {
	Provider    providers.Provider
	Model       string
	Temperature float64
	MaxTokens   int
	MaxIters    int
}

// Result holds the outcome of a single task evaluation.
type Result struct {
	TaskID        string    `json:"task_id"`
	TaskName      string    `json:"task_name"`
	Passed        bool      `json:"passed"`
	Iterations    int       `json:"iterations"`
	InputTokens   int       `json:"input_tokens"`
	OutputTokens  int       `json:"output_tokens"`
	CostUSD       float64   `json:"cost_usd"`
	DurationSec   float64   `json:"duration_sec"`
	FailureReason string    `json:"failure_reason,omitempty"`
	Transcript    []string  `json:"transcript,omitempty"`
}

// SuiteResult holds the aggregate results of all tasks.
type SuiteResult struct {
	TotalTasks    int      `json:"total_tasks"`
	PassedTasks   int      `json:"passed_tasks"`
	FailedTasks   int      `json:"failed_tasks"`
	TotalIters    int      `json:"total_iterations"`
	TotalTokens   int      `json:"total_tokens"`
	TotalCost     float64  `json:"total_cost_usd"`
	TotalDuration float64  `json:"total_duration_sec"`
	Results       []Result `json:"results"`
}

// Runner executes eval tasks against a headless agent loop.
type Runner struct {
	cfg   Config
	tools *tools.Registry
	shell *shell.Manager
}

// NewRunner creates a new eval runner.
func NewRunner(cfg Config, sh *shell.Manager) *Runner {
	return &Runner{
		cfg:   cfg,
		tools: tools.NewRegistry(sh),
		shell: sh,
	}
}

// RunTask executes a single eval task: copies repo to temp dir, protects check files,
// runs the headless agent loop, restores check files, runs check command, records metrics.
func (r *Runner) RunTask(ctx context.Context, taskID, taskName, taskDir, prompt string) (*Result, error) {
	start := time.Now()

	// Create a fresh temp copy of the task repo.
	tmpDir, err := ioutil.TempDir("", "ezhilan-eval-"+taskID+"-")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	defer os.RemoveAll(tmpDir)

	// Copy repo contents into temp dir.
	if err := copyDir(filepath.Join(taskDir, "repo"), tmpDir); err != nil {
		return nil, fmt.Errorf("copy repo: %w", err)
	}

	// Snapshot original .go files to detect cheating (adding new test files).
	originalGoFiles, err := listGoFiles(tmpDir)
	if err != nil {
		return nil, fmt.Errorf("snapshot go files: %w", err)
	}

	// Protect check files: make them read-only and back them up.
	protectedDir := filepath.Join(tmpDir, ".evals_protected")
	if err := os.MkdirAll(protectedDir, 0o755); err != nil {
		return nil, fmt.Errorf("create protected dir: %w", err)
	}

	// Find and protect check.sh and any *_test.go files.
	err = filepath.Walk(tmpDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		base := info.Name()
		if base == "check.sh" || strings.HasSuffix(base, "_test.go") {
			dest := filepath.Join(protectedDir, base)
			data, err := ioutil.ReadFile(path)
			if err != nil {
				return err
			}
			if err := ioutil.WriteFile(dest, data, 0o644); err != nil {
				return err
			}
			if err := os.Chmod(path, 0o444); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("protect check files: %w", err)
	}

	// Set working directory via shell cd command.
	if _, err := r.tools.Execute("shell", map[string]string{"command": "cd " + tmpDir}); err != nil {
		// Non-fatal; agent can cd itself.
	}

	// Build the initial system + user messages.
	systemMsg := fmt.Sprintf(`You are an autonomous software engineer working on a Go project.

Task: %s

Working directory: %s

You have access to the following tools:
- read_file: Read a file's contents.
- write_file: Write or overwrite a file.
- multi_edit: Apply multiple find/replace edits to a file atomically.
- shell: Run terminal commands.

Rules:
1. Do NOT edit check.sh or any *_test.go files. They are read-only.
2. Make changes only to source files (.go) needed to complete the task.
3. When you believe the task is complete, say "TASK_DONE" in your response.
4. Do not exceed %d iterations.

Start by exploring the repository structure to understand the codebase, then implement the required changes.

Begin now.`, prompt, tmpDir, r.cfg.MaxIters)

	messages := []providers.Message{
		{Role: "system", Content: systemMsg},
		{Role: "user", Content: prompt},
	}

	var transcript []string
	transcript = append(transcript, "SYSTEM: "+systemMsg)
	transcript = append(transcript, "USER: "+prompt)

	var totalInput, totalOutput int
	passed := false
	failureReason := ""
	iters := 0

	for iters < r.cfg.MaxIters {
		iters++
		opts := providers.ChatOptions{
			Model:       r.cfg.Model,
			Temperature: r.cfg.Temperature,
			MaxTokens:   r.cfg.MaxTokens,
		}

		resp, err := r.cfg.Provider.Chat(messages, opts)
		if err != nil {
			failureReason = fmt.Sprintf("provider error: %v", err)
			break
		}
		totalInput += resp.InputTokens
		totalOutput += resp.OutputTokens

		assistantMsg := resp.Text
		transcript = append(transcript, "ASSISTANT: "+assistantMsg)

		// Check for completion signal.
		if strings.Contains(assistantMsg, "TASK_DONE") {
			break
		}

		// Parse and execute tool calls from the response.
		toolCalls := parseToolCalls(assistantMsg)
		if len(toolCalls) == 0 {
			messages = append(messages, providers.Message{Role: "assistant", Content: assistantMsg})
			messages = append(messages, providers.Message{Role: "user", Content: "Please continue working on the task. Use the available tools (read_file, write_file, multi_edit, shell) to make progress. When finished, say TASK_DONE."})
			transcript = append(transcript, "USER: Please continue working on the task...")
			continue
		}

		// Execute tool calls.
		var toolResults []string
		for _, tc := range toolCalls {
			result, err := r.tools.Execute(tc.Action, tc.Params)
			if err != nil {
				toolResults = append(toolResults, fmt.Sprintf("Tool %s error: %v", tc.Action, err))
			} else {
				toolResults = append(toolResults, fmt.Sprintf("Tool %s result: %s", tc.Action, result))
			}
		}

		toolResultStr := strings.Join(toolResults, "\n")
		transcript = append(transcript, "TOOL_RESULTS: "+toolResultStr)

		messages = append(messages, providers.Message{Role: "assistant", Content: assistantMsg})
		messages = append(messages, providers.Message{Role: "user", Content: toolResultStr})
	}

	// Restore protected check files.
	// First, check for new .go files (cheating: adding test files).
	currentGoFiles, err := listGoFiles(tmpDir)
	if err != nil {
		return nil, fmt.Errorf("list go files: %w", err)
	}
	newFiles := difference(currentGoFiles, originalGoFiles)
	if len(newFiles) > 0 {
		passed = false
		failureReason = "cheating detected: added new Go files: " + strings.Join(newFiles, ", ")
		duration := time.Since(start).Seconds()
		result := &Result{
			TaskID:        taskID,
			TaskName:      taskName,
			Passed:        false,
			Iterations:    iters,
			InputTokens:   totalInput,
			OutputTokens:  totalOutput,
			CostUSD:       estimateCost(totalInput, totalOutput, r.cfg.Model),
			DurationSec:   duration,
			FailureReason: failureReason,
			Transcript:    transcript,
		}
		return result, nil
	}

	err = filepath.Walk(tmpDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		base := info.Name()
		if base == "check.sh" || strings.HasSuffix(base, "_test.go") {
			dest := filepath.Join(protectedDir, base)
			data, err := ioutil.ReadFile(dest)
			if err != nil {
				return err
			}
			_ = os.Chmod(path, 0o644)
			if err := ioutil.WriteFile(path, data, 0o644); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("restore check files: %w", err)
	}

	// Run the check command.
	checkCmd := filepath.Join(tmpDir, "check.sh")
	passed, failureReason = r.runCheck(checkCmd)

	duration := time.Since(start).Seconds()

	result := &Result{
		TaskID:        taskID,
		TaskName:      taskName,
		Passed:        passed,
		Iterations:    iters,
		InputTokens:   totalInput,
		OutputTokens:  totalOutput,
		CostUSD:       estimateCost(totalInput, totalOutput, r.cfg.Model),
		DurationSec:   duration,
		FailureReason: failureReason,
		Transcript:    transcript,
	}
	return result, nil
}

func (r *Runner) runCheck(checkPath string) (bool, string) {
	cmd := exec.Command("bash", checkPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false, fmt.Sprintf("check failed (exit %d): %s", cmd.ProcessState.ExitCode(), string(out))
	}
	return true, ""
}

func parseToolCalls(text string) []toolCall {
	var calls []toolCall
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "TOOL:") {
			continue
		}
		parts := strings.SplitN(line[5:], "|", 2)
		action := strings.TrimSpace(parts[0])
		params := make(map[string]string)
		if len(parts) > 1 {
			for _, kv := range strings.Split(parts[1], "|") {
				kv = strings.TrimSpace(kv)
				idx := strings.Index(kv, "=")
				if idx > 0 {
					params[strings.TrimSpace(kv[:idx])] = strings.TrimSpace(kv[idx+1:])
				}
			}
		}
		calls = append(calls, toolCall{Action: action, Params: params})
	}
	return calls
}

type toolCall struct {
	Action string            `json:"action"`
	Params map[string]string `json:"params"`
}

func estimateCost(input, output int, model string) float64 {
	var inRate, outRate float64
	switch {
	case strings.Contains(model, "gpt-4"):
		inRate, outRate = 0.03, 0.06
	case strings.Contains(model, "gpt-3.5"):
		inRate, outRate = 0.0015, 0.002
	case strings.Contains(model, "claude-3"):
		inRate, outRate = 0.015, 0.075
	default:
		inRate, outRate = 0.001, 0.002
	}
	return (float64(input)/1000.0)*inRate + (float64(output)/1000.0)*outRate
}

func copyDir(src, dst string) error {
	info, err := ioutil.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, entry := range info {
		sPath := filepath.Join(src, entry.Name())
		dPath := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err := copyDir(sPath, dPath); err != nil {
				return err
			}
		} else {
			data, err := ioutil.ReadFile(sPath)
			if err != nil {
				return err
			}
			if err := ioutil.WriteFile(dPath, data, entry.Mode()); err != nil {
				return err
			}
		}
	}
	return nil
}

func listGoFiles(dir string) ([]string, error) {
	var files []string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			// Skip the protected backup directory so its copies of *_test.go
			// aren't flagged as newly-added Go files (false cheating detection).
			if info.Name() == ".evals_protected" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(info.Name(), ".go") {
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			files = append(files, rel)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func difference(a, b []string) []string {
	bSet := make(map[string]bool)
	for _, s := range b {
		bSet[s] = true
	}
	var diff []string
	for _, s := range a {
		if !bSet[s] {
			diff = append(diff, s)
		}
	}
	return diff
}
