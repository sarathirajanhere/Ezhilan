package verification

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// TestResult represents the result of a single test.
type TestResult struct {
	Name      string    `json:"name"`
	Status    string    `json:"status"` // passed, failed, skipped
	Duration  float64   `json:"duration"`
	Output    string    `json:"output,omitempty"`
	Error     string    `json:"error,omitempty"`
	Location  string    `json:"location,omitempty"`
}

// VerificationResult represents the result of a verification run.
type VerificationResult struct {
	ID          string       `json:"id"`
	TaskID      string       `json:"task_id"`
	Type        string       `json:"type"` // test, lint, build, security, custom
	Status      string       `json:"status"` // passed, failed, skipped, error
	Tests       []TestResult `json:"tests"`
	Passed      int          `json:"passed"`
	Failed      int          `json:"failed"`
	Skipped     int          `json:"skipped"`
	Total       int          `json:"total"`
	Duration    float64      `json:"duration"`
	Output      string       `json:"output"`
	Error       string       `json:"error,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
	Artifacts   []string     `json:"artifacts"` // paths to generated artifacts
}

// VerificationEngine runs tests and verification steps.
type VerificationEngine struct {
	workingDir string
	results    []*VerificationResult
	mu         sync.Mutex
}

// NewVerificationEngine creates a new verification engine.
func NewVerificationEngine(workingDir string) *VerificationEngine {
	return &VerificationEngine{
		workingDir: workingDir,
		results:    []*VerificationResult{},
	}
}

// RunTests runs tests in the working directory.
func (v *VerificationEngine) RunTests(taskID string) (*VerificationResult, error) {
	return v.runCommand(taskID, "test", "go test ./...", []string{"go", "test", "./..."})
}

// RunBuild runs the build in the working directory.
func (v *VerificationEngine) RunBuild(taskID string) (*VerificationResult, error) {
	return v.runCommand(taskID, "build", "go build ./...", []string{"go", "build", "./..."})
}

// RunLint runs linting in the working directory.
func (v *VerificationEngine) RunLint(taskID string) (*VerificationResult, error) {
	return v.runCommand(taskID, "lint", "go vet ./...", []string{"go", "vet", "./..."})
}

// RunCustom runs a custom verification command.
func (v *VerificationEngine) RunCustom(taskID, name, command string, args ...string) (*VerificationResult, error) {
	return v.runCommand(taskID, name, command, args)
}

// runCommand executes a command and records the result.
func (v *VerificationEngine) runCommand(taskID, vType, displayCmd string, args []string) (*VerificationResult, error) {
	result := &VerificationResult{
		ID:        fmt.Sprintf("ver-%d", time.Now().UnixNano()),
		TaskID:    taskID,
		Type:      vType,
		Status:    "running",
		CreatedAt: time.Now(),
	}

	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = v.workingDir
	output, err := cmd.CombinedOutput()
	result.Output = string(output)

	duration := time.Since(time.Now()).Seconds() // will be corrected below
	_ = duration

	// Re-measure duration properly
	start := time.Now()
	cmd = exec.Command(args[0], args[1:]...)
	cmd.Dir = v.workingDir
	output, err = cmd.CombinedOutput()
	result.Output = string(output)
	result.Duration = time.Since(start).Seconds()

	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			result.Status = "failed"
			result.Error = exitErr.Error()
		} else {
			result.Status = "error"
			result.Error = err.Error()
		}
	} else {
		result.Status = "passed"
	}

	// Parse test results if it's a Go test run
	if vType == "test" {
		result.Tests, result.Passed, result.Failed, result.Skipped, result.Total = parseGoTestOutput(result.Output)
	}

	result.Artifacts = v.collectArtifacts()

	v.mu.Lock()
	v.results = append(v.results, result)
	v.mu.Unlock()

	return result, nil
}

// parseGoTestOutput parses Go test output to extract test results.
func parseGoTestOutput(output string) ([]TestResult, int, int, int, int) {
	var tests []TestResult
	passed, failed, skipped := 0, 0, 0

	// Parse lines like: --- PASS: TestName (0.00s)
	// or: --- FAIL: TestName (0.00s)
	// or: --- SKIP: TestName (0.00s)
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "--- PASS:") {
			parts := strings.Fields(line)
			if len(parts) >= 3 {
				name := parts[2]
				duration := 0.0
				if len(parts) >= 4 {
					// Parse duration like (0.00s)
					durStr := strings.Trim(parts[3], "()s")
					fmt.Sscanf(durStr, "%f", &duration)
				}
				tests = append(tests, TestResult{
					Name:     name,
					Status:   "passed",
					Duration: duration,
				})
				passed++
			}
		} else if strings.HasPrefix(line, "--- FAIL:") {
			parts := strings.Fields(line)
			if len(parts) >= 3 {
				name := parts[2]
				duration := 0.0
				if len(parts) >= 4 {
					durStr := strings.Trim(parts[3], "()s")
					fmt.Sscanf(durStr, "%f", &duration)
				}
				tests = append(tests, TestResult{
					Name:     name,
					Status:   "failed",
					Duration: duration,
				})
				failed++
			}
		} else if strings.HasPrefix(line, "--- SKIP:") {
			parts := strings.Fields(line)
			if len(parts) >= 3 {
				name := parts[2]
				duration := 0.0
				if len(parts) >= 4 {
					durStr := strings.Trim(parts[3], "()s")
					fmt.Sscanf(durStr, "%f", &duration)
				}
				tests = append(tests, TestResult{
					Name:     name,
					Status:   "skipped",
					Duration: duration,
				})
				skipped++
			}
		}
	}

	return tests, passed, failed, skipped, len(tests)
}

// collectArtifacts collects verification artifacts (coverage reports, etc.).
func (v *VerificationEngine) collectArtifacts() []string {
	var artifacts []string
	// Look for common artifact files
	artifactPatterns := []string{
		"coverage.out", "coverage.html", "test-results.xml",
		"lint-report.txt", "security-report.json",
	}
	for _, pattern := range artifactPatterns {
		path := filepath.Join(v.workingDir, pattern)
		if _, err := os.Stat(path); err == nil {
			artifacts = append(artifacts, path)
		}
	}
	return artifacts
}

// GetResults returns all verification results.
func (v *VerificationEngine) GetResults() []*VerificationResult {
	v.mu.Lock()
	defer v.mu.Unlock()
	result := make([]*VerificationResult, len(v.results))
	copy(result, v.results)
	return result
}

// GetResultsForTask returns verification results for a specific task.
func (v *VerificationEngine) GetResultsForTask(taskID string) []*VerificationResult {
	v.mu.Lock()
	defer v.mu.Unlock()

	var taskResults []*VerificationResult
	for _, result := range v.results {
		if result.TaskID == taskID {
			taskResults = append(taskResults, result)
		}
	}
	return taskResults
}

// IsTaskVerified returns true if all verification results for a task passed.
func (v *VerificationEngine) IsTaskVerified(taskID string) bool {
	taskResults := v.GetResultsForTask(taskID)
	if len(taskResults) == 0 {
		return false
	}
	for _, result := range taskResults {
		if result.Status != "passed" {
			return false
		}
	}
	return true
}

// GenerateReport generates a verification report.
func (v *VerificationEngine) GenerateReport() string {
	v.mu.Lock()
	defer v.mu.Unlock()

	totalTests := 0
	totalPassed := 0
	totalFailed := 0
	totalSkipped := 0
	totalDuration := 0.0

	for _, result := range v.results {
		totalTests += result.Total
		totalPassed += result.Passed
		totalFailed += result.Failed
		totalSkipped += result.Skipped
		totalDuration += result.Duration
	}

	report := fmt.Sprintf(`# Ezhilan Verification Report

## Summary
- Total verification runs: %d
- Total tests: %d
- Passed: %d
- Failed: %d
- Skipped: %d
- Total duration: %.2fs

## Results by Task
`, len(v.results), totalTests, totalPassed, totalFailed, totalSkipped, totalDuration)

	for _, result := range v.results {
		statusIcon := "✅"
		if result.Status == "failed" || result.Status == "error" {
			statusIcon = "❌"
		} else if result.Status == "skipped" {
			statusIcon = "⏭️"
		}
		report += fmt.Sprintf(
			"\n### %s (Task: %s)\n- Type: %s\n- Status: %s%s\n- Tests: %d passed, %d failed, %d skipped\n- Duration: %.2fs\n",
			result.ID, result.TaskID, result.Type, statusIcon, result.Status,
			result.Passed, result.Failed, result.Skipped, result.Duration,
		)
		if result.Error != "" {
			report += fmt.Sprintf("- Error: %s\n", result.Error)
		}
		if len(result.Artifacts) > 0 {
			report += fmt.Sprintf("- Artifacts: %s\n", strings.Join(result.Artifacts, ", "))
		}
	}

	return report
}
