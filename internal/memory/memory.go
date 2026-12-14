package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// MemoryEntryType represents the type of a memory entry.
type MemoryEntryType string

const (
	MemoryEntryTypeDecision     MemoryEntryType = "decision"     // architectural decision
	MemoryEntryTypeImplementation MemoryEntryType = "implementation" // implementation detail
	MemoryEntryTypeBug          MemoryEntryType = "bug"          // bug and fix
	MemoryEntryTypeConstraint   MemoryEntryType = "constraint"   // project constraint
	MemoryEntryTypePreference   MemoryEntryType = "preference"   // technology preference
	MemoryEntryTypeConvention   MemoryEntryType = "convention"   // development convention
	MemoryEntryTypeLesson       MemoryEntryType = "lesson"       // learned lesson
)

// MemoryEntry represents a single entry in project memory.
type MemoryEntry struct {
	ID        string             `json:"id"`
	Type      MemoryEntryType    `json:"type"`
	Title     string             `json:"title"`
	Content   string             `json:"content"`
	Tags      []string           `json:"tags"`
	Related   []string           `json:"related"` // related entry IDs
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
	Version   int                `json:"version"`
	Source    string             `json:"source"` // who/what created this entry
}

// ProjectMemory is the persistent project memory store.
type ProjectMemory struct {
	path    string
	entries map[string]*MemoryEntry
	mu      sync.RWMutex
}

// NewProjectMemory creates a new project memory store.
func NewProjectMemory(memDir string) *ProjectMemory {
	return &ProjectMemory{
		path:    filepath.Join(memDir, "memory.json"),
		entries: make(map[string]*MemoryEntry),
	}
}

// Load loads all memory entries from disk.
func (m *ProjectMemory) Load() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	data, err := os.ReadFile(m.path)
	if os.IsNotExist(err) {
		return nil // no memory yet
	}
	if err != nil {
		return err
	}

	var entries []MemoryEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return err
	}

	m.entries = make(map[string]*MemoryEntry)
	for i := range entries {
		m.entries[entries[i].ID] = &entries[i]
	}
	return nil
}

// Save persists all memory entries to disk.
func (m *ProjectMemory) Save() error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		return err
	}

	var entries []MemoryEntry
	for _, entry := range m.entries {
		entries = append(entries, *entry)
	}

	// Sort by creation time for deterministic output
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].CreatedAt.Before(entries[j].CreatedAt)
	})

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.path, data, 0o644)
}

// Add adds a new memory entry.
func (m *ProjectMemory) Add(entry *MemoryEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if entry.ID == "" {
		entry.ID = generateID()
	}
	now := time.Now()
	entry.CreatedAt = now
	entry.UpdatedAt = now
	entry.Version = 1

	m.entries[entry.ID] = entry
	return m.saveLocked()
}

// Update updates an existing memory entry.
func (m *ProjectMemory) Update(id string, updates func(*MemoryEntry)) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	entry, exists := m.entries[id]
	if !exists {
		return fmt.Errorf("memory entry %s not found", id)
	}

	updates(entry)
	entry.UpdatedAt = time.Now()
	entry.Version++

	return m.saveLocked()
}

// Get returns a memory entry by ID.
func (m *ProjectMemory) Get(id string) (*MemoryEntry, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	entry, exists := m.entries[id]
	if !exists {
		return nil, fmt.Errorf("memory entry %s not found", id)
	}
	return entry, nil
}

// Search searches memory entries by query.
func (m *ProjectMemory) Search(query string) []*MemoryEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()

	queryLower := strings.ToLower(query)
	var results []*MemoryEntry

	for _, entry := range m.entries {
		score := 0
		if strings.Contains(strings.ToLower(entry.Title), queryLower) {
			score += 3
		}
		if strings.Contains(strings.ToLower(entry.Content), queryLower) {
			score += 2
		}
		for _, tag := range entry.Tags {
			if strings.EqualFold(tag, query) {
				score += 5
			}
		}
		if score > 0 {
			results = append(results, entry)
		}
	}

	// Sort by score (highest first)
	sort.Slice(results, func(i, j int) bool {
		// Recompute scores for comparison
		scoreI := scoreEntry(results[i], queryLower)
		scoreJ := scoreEntry(results[j], queryLower)
		if scoreI != scoreJ {
			return scoreI > scoreJ
		}
		return results[i].UpdatedAt.After(results[j].UpdatedAt)
	})

	return results
}

// GetByType returns all entries of a given type.
func (m *ProjectMemory) GetByType(entryType MemoryEntryType) []*MemoryEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var results []*MemoryEntry
	for _, entry := range m.entries {
		if entry.Type == entryType {
			results = append(results, entry)
		}
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].UpdatedAt.After(results[j].UpdatedAt)
	})
	return results
}

// GetRelated returns entries related to the given entry ID.
func (m *ProjectMemory) GetRelated(id string) []*MemoryEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()

	entry, exists := m.entries[id]
	if !exists {
		return nil
	}

	var results []*MemoryEntry
	for _, relatedID := range entry.Related {
		if related, exists := m.entries[relatedID]; exists {
			results = append(results, related)
		}
	}
	return results
}

// saveLocked saves memory entries to disk (must be called with write lock held).
func (m *ProjectMemory) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(m.path), 0o755); err != nil {
		return err
	}

	var entries []MemoryEntry
	for _, entry := range m.entries {
		entries = append(entries, *entry)
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].CreatedAt.Before(entries[j].CreatedAt)
	})

	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(m.path, data, 0o644)
}

// generateID generates a simple unique ID.
func generateID() string {
	return fmt.Sprintf("mem-%d", time.Now().UnixNano())
}

// scoreEntry computes a relevance score for an entry.
func scoreEntry(entry *MemoryEntry, queryLower string) int {
	score := 0
	if strings.Contains(strings.ToLower(entry.Title), queryLower) {
		score += 3
	}
	if strings.Contains(strings.ToLower(entry.Content), queryLower) {
		score += 2
	}
	for _, tag := range entry.Tags {
		if strings.EqualFold(tag, queryLower) {
			score += 5
		}
	}
	return score
}
