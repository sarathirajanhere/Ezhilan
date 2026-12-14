package parallel

import (
	"fmt"
	"os/exec"
	"sync"
	"time"
)

// TaskStatus represents the status of a parallel task.
type TaskStatus string

const (
	TaskStatusPending   TaskStatus = "pending"
	TaskStatusRunning   TaskStatus = "running"
	TaskStatusCompleted TaskStatus = "completed"
	TaskStatusFailed    TaskStatus = "failed"
	TaskStatusBlocked   TaskStatus = "blocked"
	TaskStatusSkipped   TaskStatus = "skipped"
)

// ParallelTask represents a task in the parallel execution engine.
type ParallelTask struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Command     string       `json:"command"`
	Args        []string     `json:"args"`
	Status      TaskStatus   `json:"status"`
	Dependencies []string    `json:"dependencies"` // task IDs that must complete first
	Result      string       `json:"result,omitempty"`
	Error       string       `json:"error,omitempty"`
	StartedAt   *time.Time   `json:"started_at,omitempty"`
	CompletedAt *time.Time   `json:"completed_at,omitempty"`
	Duration    float64      `json:"duration,omitempty"`
}

// ExecutionResult represents the result of parallel execution.
type ExecutionResult struct {
	ID          string         `json:"id"`
	Tasks       []*ParallelTask `json:"tasks"`
	Completed   int            `json:"completed"`
	Failed      int            `json:"failed"`
	Skipped     int            `json:"skipped"`
	Total       int            `json:"total"`
	Duration    float64        `json:"duration"`
	Success     bool           `json:"success"`
}

// ParallelEngine executes tasks in parallel with dependency awareness.
type ParallelEngine struct {
	maxConcurrency int
	tasks          map[string]*ParallelTask
	mu             sync.Mutex
}

// NewParallelEngine creates a new parallel execution engine.
func NewParallelEngine(maxConcurrency int) *ParallelEngine {
	if maxConcurrency <= 0 {
		maxConcurrency = 4
	}
	return &ParallelEngine{
		maxConcurrency: maxConcurrency,
		tasks:          make(map[string]*ParallelTask),
	}
}

// AddTask adds a task to the engine.
func (e *ParallelEngine) AddTask(task *ParallelTask) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.tasks[task.ID] = task
}

// Execute runs all tasks in dependency order with concurrency limits.
func (e *ParallelEngine) Execute() *ExecutionResult {
	e.mu.Lock()
	start := time.Now()
	taskCount := len(e.tasks)
	e.mu.Unlock()

	result := &ExecutionResult{
		ID:      fmt.Sprintf("exec-%d", start.UnixNano()),
		Total:   taskCount,
	}

	// Compute execution order using topological sort
	executionOrder := e.computeExecutionOrder()
	if executionOrder == nil {
		result.Success = false
		result.Duration = time.Since(start).Seconds()
		return result
	}

	// Track task statuses
	statuses := make(map[string]TaskStatus)
	for id := range e.tasks {
		statuses[id] = TaskStatusPending
	}

	// Execute tasks in waves based on dependencies
	remaining := make(map[string]bool)
	for id := range e.tasks {
		remaining[id] = true
	}

	for len(remaining) > 0 {
		// Find ready tasks (all dependencies completed)
		var ready []string
		for id := range remaining {
			task := e.getTask(id)
			if task == nil {
				delete(remaining, id)
				continue
			}
			allDepsDone := true
			for _, depID := range task.Dependencies {
				if statuses[depID] != TaskStatusCompleted {
					allDepsDone = false
					break
				}
			}
			if allDepsDone {
				ready = append(ready, id)
			}
		}

		if len(ready) == 0 {
			// All remaining tasks are blocked (circular dependency or failed dep)
			for id := range remaining {
				task := e.getTask(id)
				if task != nil {
					task.Status = TaskStatusBlocked
					statuses[id] = TaskStatusBlocked
					result.Failed++
				}
			}
			break
		}

		// Execute ready tasks with concurrency limit
		concurrency := e.maxConcurrency
		if len(ready) < concurrency {
			concurrency = len(ready)
		}

		var wg sync.WaitGroup
		sem := make(chan struct{}, concurrency)

		for _, id := range ready {
			wg.Add(1)
			sem <- struct{}{}

			go func(taskID string) {
				defer wg.Done()
				defer func() { <-sem }()

				e.executeTask(taskID, statuses)
			}(id)
		}

		wg.Wait()

		// Remove completed tasks from remaining
		for _, id := range ready {
			delete(remaining, id)
		}
	}

	// Count results
	for _, task := range e.tasks {
		switch task.Status {
		case TaskStatusCompleted:
			result.Completed++
		case TaskStatusFailed:
			result.Failed++
		case TaskStatusSkipped:
			result.Skipped++
		}
		result.Tasks = append(result.Tasks, task)
	}

	result.Duration = time.Since(start).Seconds()
	result.Success = result.Failed == 0

	return result
}

// executeTask executes a single task.
func (e *ParallelEngine) executeTask(taskID string, statuses map[string]TaskStatus) {
	e.mu.Lock()
	task := e.tasks[taskID]
	if task == nil {
		e.mu.Unlock()
		return
	}
	task.Status = TaskStatusRunning
	now := time.Now()
	task.StartedAt = &now
	e.mu.Unlock()

	statuses[taskID] = TaskStatusRunning

	// Execute the command
	cmdOutput, err := e.runCommand(task)

	e.mu.Lock()
	defer e.mu.Unlock()

	if err != nil {
		task.Status = TaskStatusFailed
		task.Error = err.Error()
		task.Result = cmdOutput
	} else {
		task.Status = TaskStatusCompleted
		task.Result = cmdOutput
	}
	now = time.Now()
	task.CompletedAt = &now
	task.Duration = task.CompletedAt.Sub(*task.StartedAt).Seconds()

	statuses[taskID] = task.Status
}

// runCommand executes a shell command.
func (e *ParallelEngine) runCommand(task *ParallelTask) (string, error) {
	// Parse command into parts
	parts := parseCommand(task.Command)
	if len(parts) == 0 {
		return "", fmt.Errorf("empty command")
	}

	cmd := exec.Command(parts[0], append(parts[1:], task.Args...)...)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

// parseCommand splits a command string into parts.
func parseCommand(cmd string) []string {
	var parts []string
	current := ""
	inQuotes := false
	for _, ch := range cmd {
		if ch == '"' || ch == '\'' {
			inQuotes = !inQuotes
			current += string(ch)
		} else if ch == ' ' && !inQuotes {
			if current != "" {
				parts = append(parts, current)
				current = ""
			}
		} else {
			current += string(ch)
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}

func (e *ParallelEngine) getTask(id string) *ParallelTask {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.tasks[id]
}

// computeExecutionOrder computes a topological execution order.
func (e *ParallelEngine) computeExecutionOrder() []string {
	e.mu.Lock()
	defer e.mu.Unlock()

	inDegree := make(map[string]int)
	for _, task := range e.tasks {
		if _, exists := inDegree[task.ID]; !exists {
			inDegree[task.ID] = 0
		}
		for _, depID := range task.Dependencies {
			if _, exists := e.tasks[depID]; !exists {
				return nil // missing dependency
			}
			inDegree[task.ID]++
		}
	}

	var queue []string
	for id, deg := range inDegree {
		if deg == 0 {
			queue = append(queue, id)
		}
	}

	var order []string
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		order = append(order, current)

		// Find tasks that depend on current
		for _, other := range e.tasks {
			for _, d := range other.Dependencies {
				if d == current {
					inDegree[other.ID]--
					if inDegree[other.ID] == 0 {
						queue = append(queue, other.ID)
					}
				}
			}
		}
	}

	if len(order) != len(e.tasks) {
		return nil // circular dependency
	}

	return order
}
