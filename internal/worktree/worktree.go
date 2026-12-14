package worktree

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Worktree represents an isolated git worktree for a task.
type Worktree struct {
	Path    string // absolute path to the worktree
	Branch  string // git branch name
	BaseDir string // original repo directory
}

// Create checks out a new git worktree for the given task name.
// The worktree is created in <baseDir>/.ezhilan/worktrees/<taskname>/.
func Create(baseDir, taskName string) (*Worktree, error) {
	// Sanitize task name for use in a directory/branch name
	safeName := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			return r
		}
		return '-'
	}, taskName)

	wtDir := filepath.Join(baseDir, ".ezhilan", "worktrees", safeName)
	branch := "ezhilan/" + safeName

	// Ensure the base directory is a git repo
	if _, err := exec.Command("git", "-C", baseDir, "rev-parse", "--is-inside-work-tree").Output(); err != nil {
		return nil, fmt.Errorf("not a git repository: %s", baseDir)
	}

	// Create the worktree with a new branch
	if err := os.MkdirAll(filepath.Dir(wtDir), 0o755); err != nil {
		return nil, err
	}
	if err := exec.Command("git", "-C", baseDir, "worktree", "add", "-b", branch, wtDir).Run(); err != nil {
		return nil, fmt.Errorf("git worktree add: %w", err)
	}

	return &Worktree{
		Path:    wtDir,
		Branch:  branch,
		BaseDir: baseDir,
	}, nil
}

// Verify runs a command in the worktree and returns its combined output.
// A non-zero exit from the command is returned as an error with the output included.
func (wt *Worktree) Verify(cmd string) (string, error) {
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return "", fmt.Errorf("verify: empty command")
	}
	c := exec.Command(parts[0], parts[1:]...)
	c.Dir = wt.Path
	out, err := c.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("verify failed (exit %v): %s", err, string(out))
	}
	return string(out), nil
}

// Merge merges the worktree's branch back to the base repo's current branch,
// then removes the worktree.
func (wt *Worktree) Merge() error {
	// Switch to base repo's default branch
	if err := exec.Command("git", "-C", wt.BaseDir, "checkout", "-").Run(); err != nil {
		return fmt.Errorf("git checkout: %w", err)
	}
	// Merge the worktree branch
	if err := exec.Command("git", "-C", wt.BaseDir, "merge", "--no-ff", wt.Branch, "-m", fmt.Sprintf("Ezhilan: merge task branch %s", wt.Branch)).Run(); err != nil {
		return fmt.Errorf("git merge: %w", err)
	}
	return wt.Cleanup()
}

// Cleanup removes the git worktree and its branch.
func (wt *Worktree) Cleanup() error {
	// Force remove the worktree
	_ = exec.Command("git", "-C", wt.BaseDir, "worktree", "remove", "--force", wt.Path).Run()
	// Delete the branch
	_ = exec.Command("git", "-C", wt.BaseDir, "branch", "-D", wt.Branch).Run()
	// Remove the directory if anything remains
	_ = os.RemoveAll(wt.Path)
	return nil
}
