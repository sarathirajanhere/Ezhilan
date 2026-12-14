package knowledgegraph

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// Node represents a node in the knowledge graph.
type Node struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`        // file, symbol, decision, bug, commit, etc.
	Label    string            `json:"label"`       // human-readable name
	Properties map[string]string `json:"properties"`  // key-value attributes
}

// Edge represents a directed edge between two nodes.
type Edge struct {
	ID       string            `json:"id"`
	Source   string            `json:"source"`      // source node ID
	Target   string            `json:"target"`      // target node ID
	Type     string            `json:"type"`        // calls, imports, contains, fixes, etc.
	Properties map[string]string `json:"properties"`  // key-value attributes
}

// Graph is the knowledge graph.
type Graph struct {
	mu      sync.RWMutex
	nodes   map[string]*Node
	edges   map[string]*Edge
	inEdges map[string][]string   // node ID -> incoming edge IDs
	outEdges map[string][]string  // node ID -> outgoing edge IDs
	dir     string
}

// NewGraph creates a new knowledge graph.
func NewGraph(dir string) *Graph {
	return &Graph{
		nodes:    make(map[string]*Node),
		edges:    make(map[string]*Edge),
		inEdges:  make(map[string][]string),
		outEdges: make(map[string][]string),
		dir:      dir,
	}
}

// Load loads the graph from disk.
func (g *Graph) Load() error {
	g.mu.Lock()
	defer g.mu.Unlock()

	nodesPath := filepath.Join(g.dir, "nodes.json")
	edgesPath := filepath.Join(g.dir, "edges.json")

	if _, err := os.Stat(nodesPath); os.IsNotExist(err) {
		return nil // no data yet
	}

	nodeData, err := os.ReadFile(nodesPath)
	if err != nil {
		return err
	}
	var nodes []*Node
	if err := json.Unmarshal(nodeData, &nodes); err != nil {
		return err
	}
	for _, n := range nodes {
		g.nodes[n.ID] = n
	}

	if _, err := os.Stat(edgesPath); os.IsNotExist(err) {
		return nil
	}

	edgeData, err := os.ReadFile(edgesPath)
	if err != nil {
		return err
	}
	var edges []*Edge
	if err := json.Unmarshal(edgeData, &edges); err != nil {
		return err
	}
	for _, e := range edges {
		g.edges[e.ID] = e
		g.inEdges[e.Target] = append(g.inEdges[e.Target], e.ID)
		g.outEdges[e.Source] = append(g.outEdges[e.Source], e.ID)
	}
	return nil
}

// Save persists the graph to disk.
func (g *Graph) Save() error {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if err := os.MkdirAll(g.dir, 0o755); err != nil {
		return err
	}

	nodes := make([]*Node, 0, len(g.nodes))
	for _, n := range g.nodes {
		nodes = append(nodes, n)
	}
	nodeData, err := json.MarshalIndent(nodes, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(g.dir, "nodes.json"), nodeData, 0o644); err != nil {
		return err
	}

	edges := make([]*Edge, 0, len(g.edges))
	for _, e := range g.edges {
		edges = append(edges, e)
	}
	edgeData, err := json.MarshalIndent(edges, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(g.dir, "edges.json"), edgeData, 0o644)
}

// AddNode adds a node to the graph.
func (g *Graph) AddNode(node *Node) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if node.ID == "" {
		return fmt.Errorf("node ID cannot be empty")
	}
	if _, exists := g.nodes[node.ID]; exists {
		return fmt.Errorf("node %s already exists", node.ID)
	}
	g.nodes[node.ID] = node
	return nil
}

// AddEdge adds an edge to the graph.
func (g *Graph) AddEdge(edge *Edge) error {
	g.mu.Lock()
	defer g.mu.Unlock()

	if edge.ID == "" {
		return fmt.Errorf("edge ID cannot be empty")
	}
	if _, exists := g.edges[edge.ID]; exists {
		return fmt.Errorf("edge %s already exists", edge.ID)
	}
	if _, ok := g.nodes[edge.Source]; !ok {
		return fmt.Errorf("source node %s not found", edge.Source)
	}
	if _, ok := g.nodes[edge.Target]; !ok {
		return fmt.Errorf("target node %s not found", edge.Target)
	}
	g.edges[edge.ID] = edge
	g.inEdges[edge.Target] = append(g.inEdges[edge.Target], edge.ID)
	g.outEdges[edge.Source] = append(g.outEdges[edge.Source], edge.ID)
	return nil
}

// GetNode returns a node by ID.
func (g *Graph) GetNode(id string) (*Node, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	n, ok := g.nodes[id]
	return n, ok
}

// GetEdge returns an edge by ID.
func (g *Graph) GetEdge(id string) (*Edge, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	e, ok := g.edges[id]
	return e, ok
}

// OutgoingEdges returns all outgoing edges from a node.
func (g *Graph) OutgoingEdges(nodeID string) []*Edge {
	g.mu.RLock()
	defer g.mu.RUnlock()

	edgeIDs, ok := g.outEdges[nodeID]
	if !ok {
		return nil
	}

	var result []*Edge
	for _, id := range edgeIDs {
		if e, ok := g.edges[id]; ok {
			result = append(result, e)
		}
	}
	return result
}

// IncomingEdges returns all incoming edges to a node.
func (g *Graph) IncomingEdges(nodeID string) []*Edge {
	g.mu.RLock()
	defer g.mu.RUnlock()

	edgeIDs, ok := g.inEdges[nodeID]
	if !ok {
		return nil
	}

	var result []*Edge
	for _, id := range edgeIDs {
		if e, ok := g.edges[id]; ok {
			result = append(result, e)
		}
	}
	return result
}

// Neighbors returns all nodes directly connected to a node (both directions).
func (g *Graph) Neighbors(nodeID string) []*Node {
	g.mu.RLock()
	defer g.mu.RUnlock()

	seen := make(map[string]bool)
	var result []*Node

	// Outgoing neighbors
	for _, edgeID := range g.outEdges[nodeID] {
		if e, ok := g.edges[edgeID]; ok {
			if !seen[e.Target] {
				seen[e.Target] = true
				if n, ok := g.nodes[e.Target]; ok {
					result = append(result, n)
				}
			}
		}
	}

	// Incoming neighbors
	for _, edgeID := range g.inEdges[nodeID] {
		if e, ok := g.edges[edgeID]; ok {
			if !seen[e.Source] {
				seen[e.Source] = true
				if n, ok := g.nodes[e.Source]; ok {
					result = append(result, n)
				}
			}
		}
	}

	return result
}

// FindPath finds the shortest path between two nodes using BFS.
func (g *Graph) FindPath(from, to string) ([]*Node, []*Edge, error) {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if _, ok := g.nodes[from]; !ok {
		return nil, nil, fmt.Errorf("source node %s not found", from)
	}
	if _, ok := g.nodes[to]; !ok {
		return nil, nil, fmt.Errorf("target node %s not found", to)
	}

	if from == to {
		return []*Node{g.nodes[from]}, nil, nil
	}

	// BFS
	type state struct {
		nodeID  string
		path    []*Node
		edges   []*Edge
	}

	visited := make(map[string]bool)
	queue := []state{{nodeID: from, path: []*Node{g.nodes[from]}}}
	visited[from] = true

	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]

		for _, edgeID := range g.outEdges[current.nodeID] {
			e, ok := g.edges[edgeID]
			if !ok {
				continue
			}
			if e.Target == to {
				path := append([]*Node{}, current.path...)
				path = append(path, g.nodes[to])
				edges := append([]*Edge{}, current.edges...)
				edges = append(edges, e)
				return path, edges, nil
			}
			if !visited[e.Target] {
				visited[e.Target] = true
				newPath := append([]*Node{}, current.path...)
				newPath = append(newPath, g.nodes[e.Target])
				newEdges := append([]*Edge{}, current.edges...)
				newEdges = append(newEdges, e)
				queue = append(queue, state{nodeID: e.Target, path: newPath, edges: newEdges})
			}
		}
	}

	return nil, nil, fmt.Errorf("no path from %s to %s", from, to)
}

// QueryNodes returns nodes matching a type and/or label substring.
func (g *Graph) QueryNodes(nodeType, labelContains string) []*Node {
	g.mu.RLock()
	defer g.mu.RUnlock()

	var result []*Node
	for _, n := range g.nodes {
		if nodeType != "" && n.Type != nodeType {
			continue
		}
		if labelContains != "" && !contains(n.Label, labelContains) {
			continue
		}
		result = append(result, n)
	}

	// Sort by label for deterministic output
	sort.Slice(result, func(i, j int) bool {
		return result[i].Label < result[j].Label
	})
	return result
}

// QueryEdges returns edges matching a type.
func (g *Graph) QueryEdges(edgeType string) []*Edge {
	g.mu.RLock()
	defer g.mu.RUnlock()

	var result []*Edge
	for _, e := range g.edges {
		if edgeType != "" && e.Type != edgeType {
			continue
		}
		result = append(result, e)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].Source < result[j].Source ||
			(result[i].Source == result[j].Source && result[i].Target < result[j].Target) ||
			(result[i].Source == result[j].Source && result[i].Target == result[j].Target && result[i].Type < result[j].Type)
	})
	return result
}

// Stats returns graph statistics.
type Stats struct {
	NodeCount int `json:"node_count"`
	EdgeCount int `json:"edge_count"`
}

// Stats returns graph statistics.
func (g *Graph) Stats() Stats {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return Stats{NodeCount: len(g.nodes), EdgeCount: len(g.edges)}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (substr == "" || substring(s, substr))
}

func substring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func eLess(a, b *Edge) bool {
	if a.Source != b.Source {
		return a.Source < b.Source
	}
	if a.Target != b.Target {
		return a.Target < b.Target
	}
	return a.Type < b.Type
}

// DOTExport exports the graph in DOT format for visualization.
func (g *Graph) DOTExport() string {
	g.mu.RLock()
	defer g.mu.RUnlock()

	var result string
	result += "digraph G {\n"
	result += "  rankdir=LR;\n"
	result += "  node [shape=box];\n"

	for _, n := range g.nodes {
		result += fmt.Sprintf("  %s [label=%q];\n", escapeID(n.ID), escapeStr(n.Label))
	}

	for _, e := range g.edges {
		result += fmt.Sprintf("  %s -> %s [label=%q];\n", escapeID(e.Source), escapeID(e.Target), escapeStr(e.Type))
	}

	result += "}\n"
	return result
}

func escapeID(id string) string {
	// Replace non-alphanumeric characters with underscore
	var result string
	for _, c := range id {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			result += string(c)
		} else {
			result += "_"
		}
	}
	return result
}

func escapeStr(s string) string {
	var result string
	for _, c := range s {
		switch c {
		case '"':
			result += "\\\""
		case '\\':
			result += "\\\\"
		case '\n':
			result += "\\n"
		default:
			result += string(c)
		}
	}
	return result
}
