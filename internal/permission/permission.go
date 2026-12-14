package permission

import (
	"path/filepath"
	"strings"
	"sync"
)

// PermissionLevel represents the level of permission required for an action.
type PermissionLevel string

const (
	// PermissionAuto allows the action without asking.
	PermissionAuto PermissionLevel = "auto"
	// PermissionAsk requires user approval before executing.
	PermissionAsk PermissionLevel = "ask"
	// PermissionDeny blocks the action entirely.
	PermissionDeny PermissionLevel = "deny"
)

// RuleType represents the type of permission rule.
type RuleType string

const (
	// RuleTypeTool matches by tool name.
	RuleTypeTool RuleType = "tool"
	// RuleTypeCommand matches by shell command pattern.
	RuleTypeCommand RuleType = "command"
	// RuleTypePath matches by file path pattern.
	RuleTypePath RuleType = "path"
	// RuleTypeNetwork matches by network destination.
	RuleTypeNetwork RuleType = "network"
)

// Rule represents a single permission rule.
type Rule struct {
	ID      string      `json:"id"`
	Type    RuleType    `json:"type"`
	Pattern string      `json:"pattern"`   // glob pattern to match
	Level   PermissionLevel `json:"level"`     // auto, ask, deny
	Reason  string      `json:"reason,omitempty"`
}

// PermissionManager manages permission rules and decisions.
type PermissionManager struct {
	mu      sync.RWMutex
	rules   []*Rule
	defaultLevel PermissionLevel
}

// NewPermissionManager creates a new permission manager with sensible defaults.
func NewPermissionManager() *PermissionManager {
	pm := &PermissionManager{
		defaultLevel: PermissionAsk,
		rules: []*Rule{
			// Read operations are auto-approved
			{ID: "read-file", Type: RuleTypeTool, Pattern: "read_file", Level: PermissionAuto, Reason: "Read-only file operation"},
			{ID: "read-path", Type: RuleTypePath, Pattern: "**", Level: PermissionAuto, Reason: "Read-only file access"},
			
			// Write operations require approval
			{ID: "write-file", Type: RuleTypeTool, Pattern: "write_file", Level: PermissionAsk, Reason: "File modification"},
			{ID: "multi-edit", Type: RuleTypeTool, Pattern: "multi_edit", Level: PermissionAsk, Reason: "File modification"},
			{ID: "write-path", Type: RuleTypePath, Pattern: "**", Level: PermissionAsk, Reason: "File modification"},
			
			// Shell commands require approval (can be destructive)
			{ID: "shell", Type: RuleTypeTool, Pattern: "shell", Level: PermissionAsk, Reason: "Shell command execution"},
			
			// Destructive operations are denied by default
			{ID: "rm-rf", Type: RuleTypeCommand, Pattern: "rm -rf*", Level: PermissionDeny, Reason: "Destructive file deletion"},
			{ID: "sudo", Type: RuleTypeCommand, Pattern: "sudo*", Level: PermissionDeny, Reason: "Privilege escalation"},
			{ID: "chmod", Type: RuleTypeCommand, Pattern: "chmod*", Level: PermissionAsk, Reason: "Permission change"},
			
			// Network operations require approval
			{ID: "network", Type: RuleTypeNetwork, Pattern: "*", Level: PermissionAsk, Reason: "Network access"},
		},
	}
	return pm
}

// Evaluate evaluates whether an action requires approval or is denied.
func (pm *PermissionManager) Evaluate(ruleType RuleType, pattern string) (PermissionLevel, string) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()

	// Check specific rules first (most specific match wins)
	var bestMatch *Rule
	for _, rule := range pm.rules {
		if rule.Type != ruleType {
			continue
		}
		if matchPattern(rule.Pattern, pattern) {
			if bestMatch == nil || len(rule.Pattern) > len(bestMatch.Pattern) {
				bestMatch = rule
			}
		}
	}

	if bestMatch != nil {
		return bestMatch.Level, bestMatch.Reason
	}

	return pm.defaultLevel, "No matching rule, defaulting to ask"
}

// AddRule adds a new permission rule.
func (pm *PermissionManager) AddRule(rule *Rule) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.rules = append(pm.rules, rule)
}

// RemoveRule removes a permission rule by ID.
func (pm *PermissionManager) RemoveRule(id string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	var filtered []*Rule
	for _, rule := range pm.rules {
		if rule.ID != id {
			filtered = append(filtered, rule)
		}
	}
	pm.rules = filtered
}

// SetDefaultLevel sets the default permission level.
func (pm *PermissionManager) SetDefaultLevel(level PermissionLevel) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.defaultLevel = level
}

// GetRules returns all permission rules.
func (pm *PermissionManager) GetRules() []*Rule {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	result := make([]*Rule, len(pm.rules))
	copy(result, pm.rules)
	return result
}

// matchPattern checks if a pattern matches a value using simple glob matching.
func matchPattern(pattern, value string) bool {
	// Simple glob matching: * matches anything, ? matches single char
	if pattern == value {
		return true
	}
	if pattern == "*" {
		return true
	}
	if strings.HasPrefix(pattern, "*") && strings.HasSuffix(pattern, "*") {
		middle := pattern[1 : len(pattern)-1]
		return strings.Contains(value, middle)
	}
	if strings.HasPrefix(pattern, "*") {
		suffix := pattern[1:]
		return strings.HasSuffix(value, suffix)
	}
	if strings.HasSuffix(pattern, "*") {
		prefix := pattern[:len(pattern)-1]
		return strings.HasPrefix(value, prefix)
	}
	return false
}

// CanExecuteTool checks if a tool can be executed without approval.
func (pm *PermissionManager) CanExecuteTool(toolName string) (PermissionLevel, string) {
	return pm.Evaluate(RuleTypeTool, toolName)
}

// CanExecuteCommand checks if a shell command can be executed.
func (pm *PermissionManager) CanExecuteCommand(command string) (PermissionLevel, string) {
	return pm.Evaluate(RuleTypeCommand, command)
}

// CanAccessPath checks if a file path can be accessed.
func (pm *PermissionManager) CanAccessPath(path string) (PermissionLevel, string) {
	return pm.Evaluate(RuleTypePath, path)
}

// CanAccessNetwork checks if network access is allowed.
func (pm *PermissionManager) CanAccessNetwork(destination string) (PermissionLevel, string) {
	return pm.Evaluate(RuleTypeNetwork, destination)
}

// IsPathSafe checks if a file path is within safe boundaries (not outside project).
func IsPathSafe(path, projectRoot string) bool {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	absRoot, err := filepath.Abs(projectRoot)
	if err != nil {
		return false
	}
	
	// Clean both paths
	absPath = filepath.Clean(absPath)
	absRoot = filepath.Clean(absRoot)
	
	// Check if path is within project root
	return strings.HasPrefix(absPath, absRoot+string(filepath.Separator)) || absPath == absRoot
}
