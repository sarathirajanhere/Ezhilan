package main

import (
	"fmt"
	"os"
)

// Task defines a single eval task fixture.
type Task struct {
	ID     string
	Name   string
	Dir    string
	Prompt string
}

// loadTasks discovers and loads all task fixtures from the tasks directory.
func loadTasks(tasksDir string) []Task {
	tasks := []Task{
		{
			ID:     "task-01",
			Name:   "bug-fix-off-by-one",
			Dir:    filepathJoin(tasksDir, "task_01_bug_fix_off_by_one"),
			Prompt: readPrompt(filepathJoin(tasksDir, "task_01_bug_fix_off_by_one", "prompt.md")),
		},
		{
			ID:     "task-02",
			Name:   "bug-fix-nil-pointer",
			Dir:    filepathJoin(tasksDir, "task_02_bug_fix_nil_pointer"),
			Prompt: readPrompt(filepathJoin(tasksDir, "task_02_bug_fix_nil_pointer", "prompt.md")),
		},
		{
			ID:     "task-03",
			Name:   "bug-fix-ignored-error",
			Dir:    filepathJoin(tasksDir, "task_03_bug_fix_ignored_error"),
			Prompt: readPrompt(filepathJoin(tasksDir, "task_03_bug_fix_ignored_error", "prompt.md")),
		},
		{
			ID:     "task-04",
			Name:   "bug-fix-case-sensitive",
			Dir:    filepathJoin(tasksDir, "task_04_bug_fix_case_sensitive"),
			Prompt: readPrompt(filepathJoin(tasksDir, "task_04_bug_fix_case_sensitive", "prompt.md")),
		},
		{
			ID:     "task-05",
			Name:   "missing-function-is-prime",
			Dir:    filepathJoin(tasksDir, "task_05_missing_is_prime"),
			Prompt: readPrompt(filepathJoin(tasksDir, "task_05_missing_is_prime", "prompt.md")),
		},
		{
			ID:     "task-06",
			Name:   "missing-function-reverse",
			Dir:    filepathJoin(tasksDir, "task_06_missing_reverse"),
			Prompt: readPrompt(filepathJoin(tasksDir, "task_06_missing_reverse", "prompt.md")),
		},
		{
			ID:     "task-07",
			Name:   "missing-function-factorial",
			Dir:    filepathJoin(tasksDir, "task_07_missing_factorial"),
			Prompt: readPrompt(filepathJoin(tasksDir, "task_07_missing_factorial", "prompt.md")),
		},
		{
			ID:     "task-08",
			Name:   "refactor-split-file",
			Dir:    filepathJoin(tasksDir, "task_08_refactor_split_file"),
			Prompt: readPrompt(filepathJoin(tasksDir, "task_08_refactor_split_file", "prompt.md")),
		},
		{
			ID:     "task-09",
			Name:   "refactor-rename-package",
			Dir:    filepathJoin(tasksDir, "task_09_refactor_rename_package"),
			Prompt: readPrompt(filepathJoin(tasksDir, "task_09_refactor_rename_package", "prompt.md")),
		},
		{
			ID:     "task-10",
			Name:   "read-before-edit",
			Dir:    filepathJoin(tasksDir, "task_10_read_before_edit"),
			Prompt: readPrompt(filepathJoin(tasksDir, "task_10_read_before_edit", "prompt.md")),
		},
	}
	return tasks
}

func filepathJoin(parts ...string) string {
	result := ""
	for i, p := range parts {
		if i == 0 {
			result = p
		} else {
			result = result + "/" + p
		}
	}
	return result
}

func readPrompt(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Sprintf("Error reading prompt: %v", err)
	}
	return string(data)
}
