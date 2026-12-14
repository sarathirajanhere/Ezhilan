package checkpoint

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Checkpoint is a snapshot of file contents at a point in time.
type Checkpoint struct {
	ID        string            `json:"id"`
	Timestamp time.Time         `json:"timestamp"`
	Files     map[string]string `json:"files"` // path -> content
	Message   string            `json:"message"`
}

// Manager handles checkpoint creation and restoration under .ezhilan/checkpoints/.
type Manager struct {
	dir string
}

// NewManager creates a checkpoint manager for the given .ezhilan directory.
func NewManager(ezhDir string) *Manager {
	return &Manager{dir: filepath.Join(ezhDir, "checkpoints")}
}

// Create saves a snapshot of the given files and returns the checkpoint.
func (m *Manager) Create(files map[string]string, message string) (*Checkpoint, error) {
	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return nil, err
	}

	id := newID()
	cp := &Checkpoint{
		ID:        id,
		Timestamp: time.Now(),
		Files:     files,
		Message:   message,
	}

	path := filepath.Join(m.dir, id+".json")
	b, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return nil, err
	}
	return cp, nil
}

// List returns all checkpoints, newest first.
func (m *Manager) List() ([]Checkpoint, error) {
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var cps []Checkpoint
	for _, e := range entries {
		if !e.IsDir() && filepath.Ext(e.Name()) == ".json" {
			b, err := os.ReadFile(filepath.Join(m.dir, e.Name()))
			if err != nil {
				continue
			}
			var cp Checkpoint
			if err := json.Unmarshal(b, &cp); err != nil {
				continue
			}
			cps = append(cps, cp)
		}
	}
	// Sort newest first
	for i := 0; i < len(cps); i++ {
		for j := i + 1; j < len(cps); j++ {
			if cps[j].Timestamp.After(cps[i].Timestamp) {
				cps[i], cps[j] = cps[j], cps[i]
			}
		}
	}
	return cps, nil
}

// Restore writes all files from the checkpoint back to disk and returns them.
func (m *Manager) Restore(id string) (map[string]string, error) {
	b, err := os.ReadFile(filepath.Join(m.dir, id+".json"))
	if err != nil {
		return nil, err
	}
	var cp Checkpoint
	if err := json.Unmarshal(b, &cp); err != nil {
		return nil, err
	}

	for path, content := range cp.Files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			return nil, err
		}
	}
	return cp.Files, nil
}

// Delete removes a checkpoint file by id.
func (m *Manager) Delete(id string) error {
	return os.Remove(filepath.Join(m.dir, id+".json"))
}

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "checkpoint"
	}
	return hex.EncodeToString(b)
}
