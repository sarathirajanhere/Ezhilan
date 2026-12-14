package filetree

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// Node represents a file or directory in the tree.
type Node struct {
	Name     string
	Path     string
	IsDir    bool
	Children []*Node
	Expanded bool
	Level    int
}

// Tree is a file system tree view.
type Tree struct {
	root     *Node
	cursor   int // index into flat list
	flat     []*Node
	mu       sync.Mutex
}

// NewTree builds a file tree from the given root directory.
func NewTree(rootPath string) (*Tree, error) {
	rootNode, err := buildNode(rootPath, "", 0)
	if err != nil {
		return nil, err
	}
	t := &Tree{root: rootNode}
	t.rebuildFlat()
	return t, nil
}

// buildNode recursively builds a tree node from a filesystem path.
func buildNode(path, name string, level int) (*Node, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}

	node := &Node{
		Name:  name,
		Path:  path,
		IsDir: info.IsDir(),
		Level: level,
	}

	if info.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return node, nil // can't read dir, return as-is
		}

		// Sort: directories first, then files, alphabetically
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].IsDir() != entries[j].IsDir() {
				return entries[i].IsDir()
			}
			return entries[i].Name() < entries[j].Name()
		})

		// Skip hidden files and common ignore dirs
		skip := map[string]bool{
			".git": true, ".venv": true, "node_modules": true,
			".ezhilan": true, "__pycache__": true, ".mypy_cache": true,
			".ruff_cache": true, ".pytest_cache": true,
		}

		for _, entry := range entries {
			if entry.Name()[0] == '.' || skip[entry.Name()] {
				continue
			}
			childPath := filepath.Join(path, entry.Name())
			child, err := buildNode(childPath, entry.Name(), level+1)
			if err != nil {
				continue
			}
			node.Children = append(node.Children, child)
		}
	}

	return node, nil
}

// rebuildFlat flattens the tree into a list for rendering.
func (t *Tree) rebuildFlat() {
	t.flat = nil
	t.flattenNode(t.root, 0)
}

func (t *Tree) flattenNode(node *Node, indent int) {
	t.flat = append(t.flat, node)
	if node.IsDir && node.Expanded {
		for _, child := range node.Children {
			t.flattenNode(child, indent+1)
		}
	}
}

// Cursor returns the currently selected node.
func (t *Tree) Cursor() *Node {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cursor < 0 || t.cursor >= len(t.flat) {
		return nil
	}
	return t.flat[t.cursor]
}

// CursorIndex returns the current cursor index.
func (t *Tree) CursorIndex() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cursor
}

// Flat returns the flattened list of visible nodes for rendering.
func (t *Tree) Flat() []*Node {
	t.mu.Lock()
	defer t.mu.Unlock()
	result := make([]*Node, len(t.flat))
	copy(result, t.flat)
	return result
}

// Refresh rebuilds the flat list after expansion changes.
func (t *Tree) Refresh() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.rebuildFlat()
}

// Len returns the number of visible nodes.
func (t *Tree) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.flat)
}

// MoveCursor moves the cursor up or down.
func (t *Tree) MoveCursor(delta int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.cursor += delta
	if t.cursor < 0 {
		t.cursor = 0
	}
	if t.cursor >= len(t.flat) {
		t.cursor = len(t.flat) - 1
	}
}

// ToggleExpand toggles expansion of the directory at the cursor.
func (t *Tree) ToggleExpand() {
	t.mu.Lock()
	defer t.mu.Unlock()
	node := t.Cursor()
	if node != nil && node.IsDir {
		node.Expanded = !node.Expanded
		t.rebuildFlat()
		// Clamp cursor after rebuild
		if t.cursor >= len(t.flat) {
			t.cursor = len(t.flat) - 1
		}
	}
}

// PathAtCursor returns the full path of the node at cursor.
func (t *Tree) PathAtCursor() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	node := t.Cursor()
	if node == nil {
		return ""
	}
	return node.Path
}

// ensure fs import is used
var _ fs.FileInfo
