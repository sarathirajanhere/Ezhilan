package debugging

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ErrorType represents the category of an error.
type ErrorType string

const (
	ErrorTypeCompile    ErrorType = "compile"
	ErrorTypeRuntime    ErrorType = "runtime"
	ErrorTypeTest       ErrorType = "test"
	ErrorTypeSyntax     ErrorType = "syntax"
	ErrorTypeDependency ErrorType = "dependency"
	ErrorTypePermission ErrorType = "permission"
	ErrorTypeUnknown    ErrorType = "unknown"
)

// ErrorInfo represents a detected error with analysis.
type ErrorInfo struct {
	Type        ErrorType `json:"type"`
	Message     string    `json:"message"`
	File        string    `json:"file,omitempty"`
	Line        int       `json:"line,omitempty"`
	Column      int       `json:"column,omitempty"`
	StackTrace  string    `json:"stack_trace,omitempty"`
	RootCause   string    `json:"root_cause,omitempty"`
	SuggestedFix string   `json:"suggested_fix,omitempty"`
	Confidence  float64   `json:"confidence"` // 0.0 to 1.0
	DetectedAt  time.Time `json:"detected_at"`
}

// DebugResult represents the outcome of a debugging session.
type DebugResult struct {
	ID         string      `json:"id"`
	TaskID     string      `json:"task_id"`
	Errors     []ErrorInfo `json:"errors"`
	Fixed      bool        `json:"fixed"`
	Fixes      []FixAction `json:"fixes"`
	Verified   bool        `json:"verified"`
	CreatedAt  time.Time   `json:"created_at"`
}

// FixAction represents a fix that was attempted.
type FixAction struct {
	ID        string    `json:"id"`
	Action    string    `json:"action"` // edit_file, run_command, revert
	Target    string    `json:"target"`
	Description string  `json:"description"`
	Success   bool      `json:"success"`
	Error     string    `json:"error,omitempty"`
	AppliedAt time.Time `json:"applied_at"`
}

// DebugEngine detects, analyzes, and fixes errors autonomously.
type DebugEngine struct {
	workingDir string
	history    []*DebugResult
	mu         sync.Mutex
}

// NewDebugEngine creates a new debugging engine.
func NewDebugEngine(workingDir string) *DebugEngine {
	return &DebugEngine{
		workingDir: workingDir,
		history:    []*DebugResult{},
	}
}

// AnalyzeError analyzes an error message and returns structured error info.
func (d *DebugEngine) AnalyzeError(output string, taskID string) []ErrorInfo {
	var errors []ErrorInfo

	// Try to detect Go compile errors
	if goErrors := d.analyzeGoErrors(output); len(goErrors) > 0 {
		errors = append(errors, goErrors...)
	}

	// Try to detect test failures
	if testErrors := d.analyzeTestErrors(output); len(testErrors) > 0 {
		errors = append(errors, testErrors...)
	}

	// Try to detect runtime errors
	if runtimeErrors := d.analyzeRuntimeErrors(output); len(runtimeErrors) > 0 {
		errors = append(errors, runtimeErrors...)
	}

	// If no specific errors found, create a generic error
	if len(errors) == 0 && strings.TrimSpace(output) != "" {
		errors = append(errors, ErrorInfo{
			Type:        ErrorTypeUnknown,
			Message:     strings.TrimSpace(output),
			RootCause:   "unable to automatically determine root cause",
			SuggestedFix: "review the error output manually",
			Confidence:  0.1,
			DetectedAt:  time.Now(),
		})
	}

	return errors
}

// analyzeGoErrors detects Go compilation errors.
func (d *DebugEngine) analyzeGoErrors(output string) []ErrorInfo {
	var errors []ErrorInfo

	// Pattern: /path/to/file.go:line:col: message
	re := regexp.MustCompile(`(?m)^(/?[^\s]+\.go):(\d+)(?::(\d+))?:\s+(.+)$`)
	matches := re.FindAllStringSubmatch(output, -1)

	for _, match := range matches {
		if len(match) < 5 {
			continue
		}
		file := match[1]
		line := 0
		if match[2] != "" {
			fmt.Sscanf(match[2], "%d", &line)
		}
		msg := match[4]

		errType := ErrorTypeCompile
		if strings.Contains(strings.ToLower(msg), "undefined") {
			errType = ErrorTypeDependency
		} else if strings.Contains(strings.ToLower(msg), "syntax") {
			errType = ErrorTypeSyntax
		}

		errors = append(errors, ErrorInfo{
			Type:         errType,
			Message:      msg,
			File:         file,
			Line:         line,
			RootCause:    d.inferRootCause(errType, msg),
			SuggestedFix: d.suggestFix(errType, msg, file),
			Confidence:   0.8,
			DetectedAt:   time.Now(),
		})
	}

	return errors
}

// analyzeTestErrors detects test failures.
func (d *DebugEngine) analyzeTestErrors(output string) []ErrorInfo {
	var errors []ErrorInfo

	re := regexp.MustCompile(`(?m)^--- FAIL: (\w+) \((.*?)\)$`)
	matches := re.FindAllStringSubmatch(output, -1)

	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		testName := match[1]
		duration := match[2]

		errors = append(errors, ErrorInfo{
			Type:         ErrorTypeTest,
			Message:      fmt.Sprintf("test %s failed (%s)", testName, duration),
			RootCause:    "test assertion failed",
			SuggestedFix: "review test implementation and expected behavior",
			Confidence:   0.7,
			DetectedAt:   time.Now(),
		})
	}

	return errors
}

// analyzeRuntimeErrors detects runtime panics and errors.
func (d *DebugEngine) analyzeRuntimeErrors(output string) []ErrorInfo {
	var errors []ErrorInfo

	re := regexp.MustCompile(`(?m)^panic: (.+)$`)
	matches := re.FindAllStringSubmatch(output, -1)

	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		msg := match[1]

		errors = append(errors, ErrorInfo{
			Type:         ErrorTypeRuntime,
			Message:      fmt.Sprintf("panic: %s", msg),
			RootCause:    "runtime panic detected",
			SuggestedFix: "review the panicking code path for nil dereferences or invalid operations",
			Confidence:   0.9,
			DetectedAt:   time.Now(),
		})
	}

	return errors
}

// inferRootCause infers the root cause from error type and message.
func (d *DebugEngine) inferRootCause(errType ErrorType, msg string) string {
	lower := strings.ToLower(msg)

	switch errType {
	case ErrorTypeCompile:
		if strings.Contains(lower, "undefined") {
			return "undefined symbol — missing import or misspelled identifier"
		}
		if strings.Contains(lower, "cannot use") {
			return "type mismatch — incorrect type passed to function"
		}
		if strings.Contains(lower, "redeclared") {
			return "duplicate declaration — variable or function declared twice"
		}
		return "compilation error — syntax or type issue"
	case ErrorTypeSyntax:
		return "syntax error — missing bracket, semicolon, or keyword"
	case ErrorTypeDependency:
		return "missing dependency — package not imported or not installed"
	case ErrorTypeRuntime:
		return "runtime error — nil pointer, index out of bounds, or invalid operation"
	case ErrorTypeTest:
		return "test failure — assertion failed or unexpected behavior"
	default:
		return "unable to determine root cause automatically"
	}
}

// suggestFix suggests a fix based on error type and message.
func (d *DebugEngine) suggestFix(errType ErrorType, msg, file string) string {
	lower := strings.ToLower(msg)

	switch errType {
	case ErrorTypeCompile:
		if strings.Contains(lower, "undefined") {
			return "check that the symbol is imported and spelled correctly in " + file
		}
		if strings.Contains(lower, "cannot use") {
			return "verify the type of the argument matches the expected parameter type in " + file
		}
		return "review the compilation error in " + file + " and correct the syntax"
	case ErrorTypeSyntax:
		return "check for missing brackets, parentheses, or keywords in " + file
	case ErrorTypeDependency:
		return "run 'go mod tidy' to resolve missing dependencies in " + file
	case ErrorTypeTest:
		return "review the test case and expected output in " + file
	case ErrorTypeRuntime:
		return "add nil checks and bounds validation before accessing variables in " + file
	default:
		return "review the error output and apply appropriate fixes"
	}
}

// GenerateFixPlan creates a plan to fix detected errors.
func (d *DebugEngine) GenerateFixPlan(errors []ErrorInfo) []FixAction {
	var fixes []FixAction
	for i, err := range errors {
		action := FixAction{
			ID:          fmt.Sprintf("fix-%d", i),
			Action:      "edit_file",
			Target:      err.File,
			Description: err.SuggestedFix,
			Success:     false,
			AppliedAt:   time.Now(),
		}
		if err.File == "" {
			action.Action = "run_command"
			action.Target = ""
			action.Description = "run command to resolve: " + err.SuggestedFix
		}
		fixes = append(fixes, action)
	}
	return fixes
}

// RecordDebugSession records a debugging session result.
func (d *DebugEngine) RecordDebugSession(result *DebugResult) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.history = append(d.history, result)
}

// GetHistory returns all debugging sessions.
func (d *DebugEngine) GetHistory() []*DebugResult {
	d.mu.Lock()
	defer d.mu.Unlock()
	result := make([]*DebugResult, len(d.history))
	copy(result, d.history)
	return result
}
