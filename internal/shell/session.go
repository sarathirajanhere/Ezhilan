package shell

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Session is a persistent shell session. Working directory, environment,
// and background jobs persist across Exec calls.
type Session struct {
	ID       string
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	stdout   io.ReadCloser
	stderr   io.ReadCloser
	mu       sync.Mutex
	closed   bool
	cmdSeq   uint64 // per-session command sequence for unique markers
}

// NewSession starts a persistent bash shell using pipes.
func NewSession(id string) (*Session, error) {
	c := exec.Command("bash", "--noprofile", "--norc")
	c.Env = append(os.Environ(), "TERM=xterm", "PROMPT_COMMAND=", "PS1=")

	stdin, err := c.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("stdin pipe: %w", err)
	}
	stdout, err := c.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("stdout pipe: %w", err)
	}
	stderr, err := c.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("stderr pipe: %w", err)
	}

	if err := c.Start(); err != nil {
		return nil, fmt.Errorf("start shell: %w", err)
	}

	s := &Session{
		ID:      id,
		cmd:     c,
		stdin:   stdin,
		stdout:  stdout,
		stderr:  stderr,
	}

	// Discard stderr in the background so it doesn't block the shell.
	go io.Copy(io.Discard, stderr)

	// Brief settle time for the shell to be ready.
	time.Sleep(100 * time.Millisecond)

	return s, nil
}

// Exec sends a command to the persistent shell and returns its combined output.
// The shell's working directory and environment persist across calls.
// Each call uses a start/end marker pair so output is matched to the right call,
// and the marker is placed on its own line so '#' comments in the command
// cannot swallow it.
func (s *Session) Exec(command string) (string, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return "", fmt.Errorf("shell session %s is closed", s.ID)
	}
	seq := atomic.AddUint64(&s.cmdSeq, 1)
	s.mu.Unlock()

	marker := fmt.Sprintf("__EZHILAN_%d__", seq)
	// Use 2>&1 so stderr is merged into stdout. Place markers on their own
	// lines so '#' comments in the command cannot swallow the end marker.
	cmdStr := fmt.Sprintf("echo '%s_START'\n%s 2>&1\necho '__EZHILAN_EXIT_CODE_%d__'\necho '%s_END'\n", marker, command, seq, marker)

	s.mu.Lock()
	_, err := s.stdin.Write([]byte(cmdStr))
	s.mu.Unlock()
	if err != nil {
		return "", fmt.Errorf("write to shell: %w", err)
	}

	// Read output until the end marker appears on its own line or timeout.
	deadline := time.Now().Add(30 * time.Second)
	buf := make([]byte, 0, 8192)
	tmp := make([]byte, 4096)

	var exitCode int
	exitCodeFound := false

	for time.Now().Before(deadline) {
		if reader, ok := s.stdout.(interface {
			SetReadDeadline(deadline time.Time) error
		}); ok {
			_ = reader.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		}
		n, err := s.stdout.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			text := string(buf)
			if strings.Contains(text, fmt.Sprintf("%s_END", marker)) {
				// Parse output: lines between START and EXIT_CODE are the command output.
				lines := strings.Split(text, "\n")
				var outputLines []string
				inOutput := false
				for _, line := range lines {
					if line == fmt.Sprintf("%s_START", marker) {
						inOutput = true
						continue
					}
					if strings.HasPrefix(line, "__EZHILAN_EXIT_CODE_") {
						parts := strings.SplitN(line, "__", 4)
						if len(parts) >= 4 {
							fmt.Sscanf(parts[3], "%d", &exitCode)
						}
						exitCodeFound = true
						continue
					}
					if line == fmt.Sprintf("%s_END", marker) {
						break
					}
					if inOutput {
						outputLines = append(outputLines, line)
					}
				}
				output := strings.Join(outputLines, "\n")
				// Remove trailing newline from the echo of EXIT_CODE line if present
				output = strings.TrimRight(output, "\n")
				if exitCodeFound && exitCode != 0 {
					return output, fmt.Errorf("command exited with code %d: %s", exitCode, output)
				}
				return output, nil
			}
		}
		if err != nil {
			if isTimeoutErr(err) {
				continue
			}
			return "", fmt.Errorf("read from shell: %w", err)
		}
	}

	return "", fmt.Errorf("shell command timed out: %s", command)
}

// Workdir returns the session's current working directory by querying the shell.
func (s *Session) Workdir() string {
	out, _ := s.Exec("pwd")
	return strings.TrimSpace(out)
}

// Close terminates the persistent shell.
func (s *Session) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	_ = s.stdin.Close()
	_ = s.stdout.Close()
	_ = s.stderr.Close()
	if s.cmd.Process != nil {
		_ = s.cmd.Process.Kill()
	}
	return s.cmd.Wait()
}

// isTimeoutErr checks if an error is a timeout/deadline error.
func isTimeoutErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return msg == "i/o timeout" || strings.Contains(msg, "deadline exceeded") || strings.Contains(msg, "timeout")
}

// markerOnOwnLine checks if the marker appears as a complete line.
func markerOnOwnLine(buf, marker string) bool {
	text := strings.ReplaceAll(buf, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "")

	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) == marker {
			return true
		}
	}
	return false
}

// cleanShellOutput removes the echoed command and the done marker from raw output.
func cleanShellOutput(raw, marker string) string {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "")

	lines := strings.Split(text, "\n")

	// Find the output marker line (last occurrence).
	markerIdx := -1
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) == marker {
			markerIdx = i
			break
		}
	}
	if markerIdx < 0 {
		return strings.TrimSpace(raw)
	}
	beforeLines := lines[:markerIdx]

	// Remove any line that contains the marker (the echoed command line).
	var filtered []string
	for _, line := range beforeLines {
		if strings.Contains(line, marker) {
			continue
		}
		filtered = append(filtered, line)
	}

	// Strip trailing empty lines.
	for len(filtered) > 0 && strings.TrimSpace(filtered[len(filtered)-1]) == "" {
		filtered = filtered[:len(filtered)-1]
	}

	return strings.TrimSpace(strings.Join(filtered, "\n"))
}

// Manager holds persistent shell sessions by ID.
type Manager struct {
	sessions map[string]*Session
	mu       sync.RWMutex
}

// NewManager creates a shell session manager.
func NewManager() *Manager {
	return &Manager{sessions: make(map[string]*Session)}
}

// GetOrCreate returns an existing session or creates a new one.
func (m *Manager) GetOrCreate(id string) (*Session, error) {
	m.mu.RLock()
	s, ok := m.sessions[id]
	m.mu.RUnlock()
	if ok {
		return s, nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.sessions[id]; ok {
		return s, nil
	}
	s, err := NewSession(id)
	if err != nil {
		return nil, err
	}
	m.sessions[id] = s
	return s, nil
}

// List returns all session IDs.
func (m *Manager) List() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	ids := make([]string, 0, len(m.sessions))
	for id := range m.sessions {
		ids = append(ids, id)
	}
	return ids
}

// Close stops all sessions.
func (m *Manager) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.sessions {
		_ = s.Close()
		delete(m.sessions, id)
	}
	return nil
}
