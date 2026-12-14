package planning

import (
	"fmt"
	"strings"
)

// Planner decomposes objectives into executable task graphs.
type Planner struct{}

// NewPlanner creates a new Planner.
func NewPlanner() *Planner {
	return &Planner{}
}

// DecomposeObjective breaks a high-level objective into a dependency-aware task graph.
func (p *Planner) DecomposeObjective(objective string) (*Plan, error) {
	plan := NewPlan("plan-1", objective)

	// Analyze the objective to determine task types needed
	taskTypes := analyzeObjective(objective)

	// Build tasks based on detected types
	taskCounter := 0
	addTask := func(name, description string, priority TaskPriority, deps ...string) *Task {
		taskCounter++
		id := fmt.Sprintf("task-%d", taskCounter)
		task := NewTask(id, name, description, priority, deps...)
		plan.AddTask(task)
		return task
	}

	// Phase 1: Understand and Research (always first)
	researchTask := addTask(
		"Understand and research requirements",
		"Analyze the objective, research technical requirements, and clarify ambiguities",
		TaskPriorityCritical,
	)
	designTask := addTask(
		"Design software architecture",
		"Design the system architecture based on research findings",
		TaskPriorityHigh,
		researchTask.ID,
	)

	// Phase 2: Implementation planning
	planTask := addTask(
		"Create implementation plan",
		"Break down the design into implementation tasks with dependencies",
		TaskPriorityHigh,
		designTask.ID,
	)

	// Phase 3: Implementation (based on detected types)
	var implTasks []string
	for _, tType := range taskTypes {
		switch tType {
		case "backend":
			implTasks = append(implTasks, addTask(
				"Implement backend services",
				"Implement backend API, business logic, and data layer",
				TaskPriorityHigh,
				planTask.ID,
			).ID)
		case "frontend":
			implTasks = append(implTasks, addTask(
				"Implement frontend UI",
				"Implement frontend user interface and client-side logic",
				TaskPriorityHigh,
				planTask.ID,
			).ID)
		case "database":
			implTasks = append(implTasks, addTask(
				"Design and implement database schema",
				"Design database schema and implement data access layer",
				TaskPriorityHigh,
				planTask.ID,
			).ID)
		case "testing":
			implTasks = append(implTasks, addTask(
				"Write and execute tests",
				"Write unit, integration, and end-to-end tests",
				TaskPriorityHigh,
				planTask.ID,
			).ID)
		}
	}

	// If no specific types detected, default to generic implementation
	if len(implTasks) == 0 {
		implTasks = append(implTasks, addTask(
			"Implement solution",
			"Implement the core solution based on the design",
			TaskPriorityHigh,
			planTask.ID,
		).ID)
	}

	// Phase 4: Verification
	verifyTask := addTask(
		"Verify implementation",
		"Run tests, verify acceptance criteria, and validate the solution",
		TaskPriorityCritical,
		implTasks...,
	)

	// Phase 5: Delivery
	addTask(
		"Deliver final report",
		"Generate documentation, deliver final report, and confirm completion",
		TaskPriorityNormal,
		verifyTask.ID,
	)

	return plan, nil
}

// analyzeObjective examines the objective text to determine what types of tasks are needed.
func analyzeObjective(objective string) []string {
	lower := strings.ToLower(objective)
	var types []string

	// Check for backend indicators
	if strings.Contains(lower, "api") || strings.Contains(lower, "backend") ||
		strings.Contains(lower, "server") || strings.Contains(lower, "service") {
		types = append(types, "backend")
	}

	// Check for frontend indicators
	if strings.Contains(lower, "frontend") || strings.Contains(lower, "ui") ||
		strings.Contains(lower, "interface") || strings.Contains(lower, "react") ||
		strings.Contains(lower, "vue") || strings.Contains(lower, "angular") {
		types = append(types, "frontend")
	}

	// Check for database indicators
	if strings.Contains(lower, "database") || strings.Contains(lower, "db") ||
		strings.Contains(lower, "sql") || strings.Contains(lower, "postgres") ||
		strings.Contains(lower, "mysql") || strings.Contains(lower, "schema") {
		types = append(types, "database")
	}

	// Check for testing indicators
	if strings.Contains(lower, "test") || strings.Contains(lower, "testing") ||
		strings.Contains(lower, "verify") || strings.Contains(lower, "qa") {
		types = append(types, "testing")
	}

	// Check for security indicators
	if strings.Contains(lower, "security") || strings.Contains(lower, "auth") ||
		strings.Contains(lower, "encrypt") || strings.Contains(lower, "permission") {
		types = append(types, "security")
	}

	return types
}

// RevisePlan dynamically revises a plan after a failure or new information.
func (p *Planner) RevisePlan(plan *Plan, failedTaskID string, failureReason string) error {
	task, ok := plan.Tasks[failedTaskID]
	if !ok {
		return fmt.Errorf("task %s not found in plan", failedTaskID)
	}

	// Mark the failed task
	task.Status = TaskStatusFailed
	task.Error = failureReason
	task.Attempts++

	// If task can be retried, reset to pending
	if task.Attempts < task.MaxAttempts {
		task.Status = TaskStatusPending
		task.StartedAt = nil
		task.CompletedAt = nil
		return nil
	}

	// If max attempts reached, mark dependents as blocked
	for _, depID := range task.Dependents {
		dep := plan.Tasks[depID]
		if dep.Status == TaskStatusPending {
			dep.Status = TaskStatusBlocked
		}
	}

	return nil
}
