package planning

import (
	"fmt"
	"sort"
	"time"
)

// TaskStatus represents the lifecycle state of a task.
type TaskStatus string

const (
	TaskStatusPending   TaskStatus = "pending"
	TaskStatusInProgress TaskStatus = "in_progress"
	TaskStatusBlocked    TaskStatus = "blocked"
	TaskStatusCompleted  TaskStatus = "completed"
	TaskStatusFailed     TaskStatus = "failed"
	TaskStatusCancelled  TaskStatus = "cancelled"
)

// TaskPriority represents the execution priority of a task.
type TaskPriority int

const (
	TaskPriorityLow    TaskPriority = 1
	TaskPriorityNormal TaskPriority = 2
	TaskPriorityHigh   TaskPriority = 3
	TaskPriorityCritical TaskPriority = 4
)

// Task represents a single unit of work in a plan.
type Task struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Status      TaskStatus     `json:"status"`
	Priority    TaskPriority   `json:"priority"`
	Dependencies []string      `json:"dependencies"` // task IDs this task depends on
	Dependents   []string      `json:"dependents"`   // task IDs that depend on this task
	Result       string         `json:"result,omitempty"`
	Error        string         `json:"error,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	StartedAt    *time.Time     `json:"started_at,omitempty"`
	CompletedAt  *time.Time     `json:"completed_at,omitempty"`
	AgentID      string         `json:"agent_id,omitempty"` // assigned specialist agent
	Attempts     int            `json:"attempts"`
	MaxAttempts  int            `json:"max_attempts"`
}

// Plan represents an executable plan for achieving an objective.
type Plan struct {
	ID          string    `json:"id"`
	Objective   string    `json:"objective"`
	Tasks       map[string]*Task `json:"tasks"`
	TaskOrder   []string   `json:"task_order"` // topological order
	Status      TaskStatus  `json:"status"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
	CompletedAt *time.Time  `json:"completed_at,omitempty"`
}

// NewTask creates a new task with default values.
func NewTask(id, name, description string, priority TaskPriority, dependencies ...string) *Task {
	return &Task{
		ID:          id,
		Name:        name,
		Description: description,
		Status:      TaskStatusPending,
		Priority:    priority,
		Dependencies: dependencies,
		Dependents:   []string{},
		MaxAttempts:  3,
		CreatedAt:    time.Now(),
	}
}

// NewPlan creates a new plan for the given objective.
func NewPlan(id, objective string) *Plan {
	return &Plan{
		ID:        id,
		Objective: objective,
		Tasks:     make(map[string]*Task),
		Status:    TaskStatusPending,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

// AddTask adds a task to the plan and updates dependency relationships.
func (p *Plan) AddTask(task *Task) error {
	if _, exists := p.Tasks[task.ID]; exists {
		return fmt.Errorf("task %s already exists in plan", task.ID)
	}

	p.Tasks[task.ID] = task

	// Update dependents for each dependency
	for _, depID := range task.Dependencies {
		if dep, exists := p.Tasks[depID]; exists {
			dep.Dependents = append(dep.Dependents, task.ID)
		}
	}

	p.UpdatedAt = time.Now()
	return nil
}

// GetTask returns a task by ID, or nil if not found.
func (p *Plan) GetTask(id string) *Task {
	return p.Tasks[id]
}

// GetReadyTasks returns tasks that are pending and have all dependencies completed.
func (p *Plan) GetReadyTasks() []*Task {
	var ready []*Task
	for _, task := range p.Tasks {
		if task.Status != TaskStatusPending {
			continue
		}
		allDepsDone := true
		for _, depID := range task.Dependencies {
			dep := p.Tasks[depID]
			if dep == nil || dep.Status != TaskStatusCompleted {
				allDepsDone = false
				break
			}
		}
		if allDepsDone {
			ready = append(ready, task)
		}
	}

	// Sort by priority (highest first), then by creation time
	sort.Slice(ready, func(i, j int) bool {
		if ready[i].Priority != ready[j].Priority {
			return ready[i].Priority > ready[j].Priority
		}
		return ready[i].CreatedAt.Before(ready[j].CreatedAt)
	})
	return ready
}

// GetBlockedTasks returns tasks that are pending but have unmet dependencies.
func (p *Plan) GetBlockedTasks() []*Task {
	var blocked []*Task
	for _, task := range p.Tasks {
		if task.Status != TaskStatusPending {
			continue
		}
		for _, depID := range task.Dependencies {
			dep := p.Tasks[depID]
			if dep == nil || dep.Status != TaskStatusCompleted {
				blocked = append(blocked, task)
				break
			}
		}
	}
	return blocked
}

// GetTaskCompletion returns the percentage of tasks completed.
func (p *Plan) GetTaskCompletion() float64 {
	if len(p.Tasks) == 0 {
		return 0
	}
	completed := 0
	for _, task := range p.Tasks {
		if task.Status == TaskStatusCompleted {
			completed++
		}
	}
	return float64(completed) / float64(len(p.Tasks)) * 100
}

// IsComplete returns true if all tasks are completed or cancelled.
func (p *Plan) IsComplete() bool {
	for _, task := range p.Tasks {
		if task.Status != TaskStatusCompleted && task.Status != TaskStatusCancelled {
			return false
		}
	}
	return true
}

// IsFailed returns true if any task has failed and cannot be retried.
func (p *Plan) IsFailed() bool {
	for _, task := range p.Tasks {
		if task.Status == TaskStatusFailed && task.Attempts >= task.MaxAttempts {
			return true
		}
	}
	return false
}

// MarkTaskStarted marks a task as in progress.
func (p *Plan) MarkTaskStarted(id string) error {
	task, ok := p.Tasks[id]
	if !ok {
		return fmt.Errorf("task %s not found", id)
	}
	task.Status = TaskStatusInProgress
	now := time.Now()
	task.StartedAt = &now
	task.Attempts++
	p.UpdatedAt = time.Now()
	return nil
}

// MarkTaskCompleted marks a task as completed with a result.
func (p *Plan) MarkTaskCompleted(id, result string) error {
	task, ok := p.Tasks[id]
	if !ok {
		return fmt.Errorf("task %s not found", id)
	}
	task.Status = TaskStatusCompleted
	task.Result = result
	now := time.Now()
	task.CompletedAt = &now
	p.UpdatedAt = time.Now()
	return nil
}

// MarkTaskFailed marks a task as failed with an error.
func (p *Plan) MarkTaskFailed(id, error string) error {
	task, ok := p.Tasks[id]
	if !ok {
		return fmt.Errorf("task %s not found", id)
	}
	task.Status = TaskStatusFailed
	task.Error = error
	p.UpdatedAt = time.Now()
	return nil
}

// MarkTaskBlocked marks a task as blocked.
func (p *Plan) MarkTaskBlocked(id string) error {
	task, ok := p.Tasks[id]
	if !ok {
		return fmt.Errorf("task %s not found", id)
	}
	task.Status = TaskStatusBlocked
	p.UpdatedAt = time.Now()
	return nil
}

// ValidatePlan checks for circular dependencies and missing dependencies.
func (p *Plan) ValidatePlan() error {
	// Check for missing dependencies
	for _, task := range p.Tasks {
		for _, depID := range task.Dependencies {
			if _, exists := p.Tasks[depID]; !exists {
				return fmt.Errorf("task %s depends on missing task %s", task.ID, depID)
			}
		}
	}

	// Check for circular dependencies using DFS
	visited := make(map[string]bool)
	recStack := make(map[string]bool)

	var hasCycle func(string) bool
	hasCycle = func(id string) bool {
		if recStack[id] {
			return true // cycle detected
		}
		if visited[id] {
			return false
		}
		visited[id] = true
		recStack[id] = true

		task := p.Tasks[id]
		for _, depID := range task.Dependencies {
			if hasCycle(depID) {
				return true
			}
		}

		recStack[id] = false
		return false
	}

	for _, task := range p.Tasks {
		if hasCycle(task.ID) {
			return fmt.Errorf("circular dependency detected involving task %s", task.ID)
		}
	}

	return nil
}

// ComputeTopologicalOrder returns tasks in dependency order (dependencies first).
func (p *Plan) ComputeTopologicalOrder() ([]string, error) {
	if err := p.ValidatePlan(); err != nil {
		return nil, err
	}

	inDegree := make(map[string]int)
	for _, task := range p.Tasks {
		if _, exists := inDegree[task.ID]; !exists {
			inDegree[task.ID] = 0
		}
		for range task.Dependencies {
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
		// Sort queue by priority for deterministic ordering
		sort.Slice(queue, func(i, j int) bool {
			return p.Tasks[queue[i]].Priority > p.Tasks[queue[j]].Priority
		})
		current := queue[0]
		queue = queue[1:]
		order = append(order, current)

		task := p.Tasks[current]
		for _, depID := range task.Dependents {
			inDegree[depID]--
			if inDegree[depID] == 0 {
				queue = append(queue, depID)
			}
		}
	}

	if len(order) != len(p.Tasks) {
		return nil, fmt.Errorf("cycle detected in plan dependencies")
	}

	return order, nil
}
