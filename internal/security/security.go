package security

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Severity represents the severity of a security finding.
type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityHigh     Severity = "high"
	SeverityMedium   Severity = "medium"
	SeverityLow      Severity = "low"
	SeverityInfo     Severity = "info"
)

// Finding represents a security finding.
type Finding struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`     // secret, vulnerability, permission, command
	Severity  Severity  `json:"severity"`
	Title     string    `json:"title"`
	Description string  `json:"description"`
	File      string    `json:"file,omitempty"`
	Line      int       `json:"line,omitempty"`
	Evidence  string    `json:"evidence,omitempty"`
	Remediation string `json:"remediation"`
	DetectedAt time.Time `json:"detected_at"`
}

// SecurityGuardian scans for security issues.
type SecurityGuardian struct {
	workingDir string
	findings   []*Finding
	mu         sync.Mutex
}

// NewSecurityGuardian creates a new security guardian.
func NewSecurityGuardian(workingDir string) *SecurityGuardian {
	return &SecurityGuardian{
		workingDir: workingDir,
		findings:   []*Finding{},
	}
}

// Scan scans the working directory for security issues.
func (s *SecurityGuardian) Scan() ([]*Finding, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.findings = []*Finding{}

	// Scan for secrets
	secretFindings := s.scanForSecrets()
	s.findings = append(s.findings, secretFindings...)

	// Scan for dangerous commands in scripts
	commandFindings := s.scanForDangerousCommands()
	s.findings = append(s.findings, commandFindings...)

	// Scan for file permissions
	permissionFindings := s.scanFilePermissions()
	s.findings = append(s.findings, permissionFindings...)

	return s.findings, nil
}

// scanForSecrets scans for hardcoded secrets in files.
func (s *SecurityGuardian) scanForSecrets() []*Finding {
	var findings []*Finding

	secretPatterns := []struct {
		name   string
		regex  *regexp.Regexp
		sev    Severity
	}{
		{"AWS Access Key", regexp.MustCompile(`(?i)AKIA[0-9A-Z]{16}`), SeverityCritical},
		{"AWS Secret Key", regexp.MustCompile(`(?i)[0-9a-zA-Z/+]{40}`), SeverityHigh},
		{"GitHub Token", regexp.MustCompile(`(?i)ghp_[0-9a-zA-Z]{36}`), SeverityCritical},
		{"Generic API Key", regexp.MustCompile(`(?i)(api[_-]?key|apikey)[_-]?[:=][\\s]*['\"]?([0-9a-zA-Z_-]{20,})['\"]?`), SeverityHigh},
		{"Password", regexp.MustCompile(`(?i)(password|passwd|pwd)[_-]?[:=][\\s]*['\"]?([^'\"\\s]{8,})['\"]?`), SeverityHigh},
		{"Private Key", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`), SeverityCritical},
	}

	filepath.Walk(s.workingDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}

		// Skip hidden dirs and common ignore patterns
		relPath, _ := filepath.Rel(s.workingDir, path)
		parts := strings.Split(relPath, string(filepath.Separator))
		for _, part := range parts {
			if strings.HasPrefix(part, ".") || part == "node_modules" || part == "vendor" || part == ".git" {
				return nil
			}
		}

		// Only scan text files
		if !isTextFile(path) {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		content := string(data)

		for _, pattern := range secretPatterns {
			re := pattern.regex
			matches := re.FindAllStringSubmatch(content, -1)
			for _, match := range matches {
				if len(match) < 2 {
					continue
				}
				// Find line number
				lineNum := findLineNumber(content, match[0])
				findings = append(findings, &Finding{
					ID:          fmt.Sprintf("sec-%d", time.Now().UnixNano()+int64(len(findings))),
					Type:        "secret",
					Severity:    pattern.sev,
					Title:       fmt.Sprintf("Hardcoded %s detected", pattern.name),
					Description: fmt.Sprintf("Potential %s found in source code", pattern.name),
					File:        relPath,
					Line:        lineNum,
					Evidence:    truncate(match[0], 100),
					Remediation: fmt.Sprintf("Move %s to environment variable or secret manager", pattern.name),
					DetectedAt:  time.Now(),
				})
			}
		}
		return nil
	})

	return findings
}

// scanForDangerousCommands scans shell scripts for dangerous commands.
func (s *SecurityGuardian) scanForDangerousCommands() []*Finding {
	var findings []*Finding

	dangerousPatterns := []struct {
		name   string
		regex  *regexp.Regexp
		sev    Severity
	}{
		{"rm -rf", regexp.MustCompile(`rm\s+-rf\s+`), SeverityHigh},
		{"sudo", regexp.MustCompile(`\bsudo\b`), SeverityMedium},
		{"curl | bash", regexp.MustCompile(`curl\s+.*\|\s*bash`), SeverityHigh},
		{"wget | bash", regexp.MustCompile(`wget\s+.*\|\s*bash`), SeverityHigh},
		{"chmod 777", regexp.MustCompile(`chmod\s+777`), SeverityMedium},
		{"chown", regexp.MustCompile(`\bchown\b`), SeverityLow},
	}

	filepath.Walk(s.workingDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}

		relPath, _ := filepath.Rel(s.workingDir, path)
		parts := strings.Split(relPath, string(filepath.Separator))
		for _, part := range parts {
			if strings.HasPrefix(part, ".") || part == "node_modules" || part == "vendor" || part == ".git" {
				return nil
			}
		}

		ext := filepath.Ext(path)
		if ext != ".sh" && ext != ".bash" && ext != ".zsh" && ext != ".py" && ext != ".go" {
			return nil
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}

		content := string(data)

		for _, pattern := range dangerousPatterns {
			re := pattern.regex
			matches := re.FindAllStringSubmatch(content, -1)
			for _, match := range matches {
				if len(match) < 1 {
					continue
				}
				lineNum := findLineNumber(content, match[0])
				findings = append(findings, &Finding{
					ID:          fmt.Sprintf("sec-%d", time.Now().UnixNano()+int64(len(findings))),
					Type:        "command",
					Severity:    pattern.sev,
					Title:       fmt.Sprintf("Dangerous command: %s", pattern.name),
					Description: fmt.Sprintf("Potentially dangerous command '%s' found in script", pattern.name),
					File:        relPath,
					Line:        lineNum,
					Evidence:    truncate(match[0], 100),
					Remediation: fmt.Sprintf("Review and restrict use of %s", pattern.name),
					DetectedAt:  time.Now(),
				})
			}
		}
		return nil
	})

	return findings
}

// scanFilePermissions checks for overly permissive file permissions.
func (s *SecurityGuardian) scanFilePermissions() []*Finding {
	var findings []*Finding

	filepath.Walk(s.workingDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}

		// Check for world-writable files
		mode := info.Mode()
		if mode&0o002 != 0 {
			relPath, _ := filepath.Rel(s.workingDir, path)
			findings = append(findings, &Finding{
				ID:          fmt.Sprintf("sec-%d", time.Now().UnixNano()+int64(len(findings))),
				Type:        "permission",
				Severity:    SeverityMedium,
				Title:       "World-writable file",
				Description: "File is writable by all users",
				File:        relPath,
				Remediation: "Restrict file permissions with chmod o-w",
				DetectedAt:  time.Now(),
			})
		}
		return nil
	})

	return findings
}

// isTextFile checks if a file is likely a text file.
func isTextFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	textExts := map[string]bool{
		".go": true, ".py": true, ".js": true, ".ts": true, ".tsx": true,
		".jsx": true, ".java": true, ".cpp": true, ".c": true, ".h": true,
		".hpp": true, ".cs": true, ".rb": true, ".php": true, ".sh": true,
		".bash": true, ".zsh": true, ".json": true, ".yaml": true, ".yml": true,
		".toml": true, ".xml": true, ".html": true, ".css": true, ".sql": true,
		".env": true, ".conf": true, ".cfg": true, ".ini": true, ".md": true,
		".txt": true, ".rst": true, ".log": true,
	}
	return textExts[ext]
}

// findLineNumber finds the line number of a match in content.
func findLineNumber(content, match string) int {
	idx := strings.Index(content, match)
	if idx < 0 {
		return 0
	}
	return strings.Count(content[:idx], "\n") + 1
}

// truncate truncates a string to maxLen characters.
func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// GetFindings returns all security findings.
func (s *SecurityGuardian) GetFindings() []*Finding {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make([]*Finding, len(s.findings))
	copy(result, s.findings)
	return result
}

// GetFindingsBySeverity returns findings filtered by severity.
func (s *SecurityGuardian) GetFindingsBySeverity(sev Severity) []*Finding {
	s.mu.Lock()
	defer s.mu.Unlock()

	var results []*Finding
	for _, f := range s.findings {
		if f.Severity == sev {
			results = append(results, f)
		}
	}
	return results
}

// HasCriticalFindings returns true if there are critical findings.
func (s *SecurityGuardian) HasCriticalFindings() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, f := range s.findings {
		if f.Severity == SeverityCritical {
			return true
		}
	}
	return false
}
