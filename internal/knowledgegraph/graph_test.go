package knowledgegraph

import (
	"testing"
)

func TestGraphAddNodeAndEdge(t *testing.T) {
	dir := t.TempDir()
	g := NewGraph(dir)

	// Add nodes
	n1 := &Node{ID: "n1", Type: "file", Label: "main.go", Properties: map[string]string{"path": "/src/main.go"}}
	n2 := &Node{ID: "n2", Type: "symbol", Label: "main()", Properties: map[string]string{"line": "10"}}
	if err := g.AddNode(n1); err != nil {
		t.Fatalf("add node n1: %v", err)
	}
	if err := g.AddNode(n2); err != nil {
		t.Fatalf("add node n2: %v", err)
	}

	// Add edge
	e1 := &Edge{ID: "e1", Source: "n1", Target: "n2", Type: "contains", Properties: map[string]string{}}
	if err := g.AddEdge(e1); err != nil {
		t.Fatalf("add edge e1: %v", err)
	}

	// Get node
	node, ok := g.GetNode("n1")
	if !ok {
		t.Fatal("node n1 not found")
	}
	if node.Label != "main.go" {
		t.Errorf("expected label main.go, got %s", node.Label)
	}

	// Get edge
	edge, ok := g.GetEdge("e1")
	if !ok {
		t.Fatal("edge e1 not found")
	}
	if edge.Type != "contains" {
		t.Errorf("expected type contains, got %s", edge.Type)
	}

	// Outgoing edges
	out := g.OutgoingEdges("n1")
	if len(out) != 1 || out[0].ID != "e1" {
		t.Errorf("expected 1 outgoing edge, got %d", len(out))
	}

	// Incoming edges
	in := g.IncomingEdges("n2")
	if len(in) != 1 || in[0].ID != "e1" {
		t.Errorf("expected 1 incoming edge, got %d", len(in))
	}

	// Neighbors
	neigh := g.Neighbors("n1")
	if len(neigh) != 1 || neigh[0].ID != "n2" {
		t.Errorf("expected 1 neighbor, got %d", len(neigh))
	}
}

func TestGraphDuplicateNode(t *testing.T) {
	dir := t.TempDir()
	g := NewGraph(dir)

	n1 := &Node{ID: "n1", Type: "file", Label: "test.go"}
	if err := g.AddNode(n1); err != nil {
		t.Fatalf("add node: %v", err)
	}
	if err := g.AddNode(n1); err == nil {
		t.Error("expected error for duplicate node")
	}
}

func TestGraphEdgeMissingNode(t *testing.T) {
	dir := t.TempDir()
	g := NewGraph(dir)

	e1 := &Edge{ID: "e1", Source: "nonexistent", Target: "n2", Type: "calls"}
	if err := g.AddEdge(e1); err == nil {
		t.Error("expected error for edge with missing source node")
	}
}

func TestGraphFindPath(t *testing.T) {
	dir := t.TempDir()
	g := NewGraph(dir)

	// n1 -> n2 -> n3
	n1 := &Node{ID: "n1", Type: "file", Label: "a.go"}
	n2 := &Node{ID: "n2", Type: "file", Label: "b.go"}
	n3 := &Node{ID: "n3", Type: "file", Label: "c.go"}
	g.AddNode(n1)
	g.AddNode(n2)
	g.AddNode(n3)

	g.AddEdge(&Edge{ID: "e1", Source: "n1", Target: "n2", Type: "imports"})
	g.AddEdge(&Edge{ID: "e2", Source: "n2", Target: "n3", Type: "imports"})

	path, edges, err := g.FindPath("n1", "n3")
	if err != nil {
		t.Fatalf("find path: %v", err)
	}
	if len(path) != 3 {
		t.Errorf("expected 3 nodes in path, got %d", len(path))
	}
	if len(edges) != 2 {
		t.Errorf("expected 2 edges in path, got %d", len(edges))
	}
}

func TestGraphFindPathNoPath(t *testing.T) {
	dir := t.TempDir()
	g := NewGraph(dir)

	n1 := &Node{ID: "n1", Type: "file", Label: "a.go"}
	n2 := &Node{ID: "n2", Type: "file", Label: "b.go"}
	g.AddNode(n1)
	g.AddNode(n2)

	if _, _, err := g.FindPath("n1", "n2"); err == nil {
		t.Error("expected error for no path")
	}
}

func TestGraphQueryNodes(t *testing.T) {
	dir := t.TempDir()
	g := NewGraph(dir)

	g.AddNode(&Node{ID: "n1", Type: "file", Label: "main.go"})
	g.AddNode(&Node{ID: "n2", Type: "file", Label: "util.go"})
	g.AddNode(&Node{ID: "n3", Type: "symbol", Label: "main()"})

	files := g.QueryNodes("file", "")
	if len(files) != 2 {
		t.Errorf("expected 2 files, got %d", len(files))
	}

	mainFiles := g.QueryNodes("file", "main")
	if len(mainFiles) != 1 || mainFiles[0].Label != "main.go" {
		t.Errorf("expected 1 file matching 'main', got %d", len(mainFiles))
	}
}

func TestGraphQueryEdges(t *testing.T) {
	dir := t.TempDir()
	g := NewGraph(dir)

	g.AddNode(&Node{ID: "n1", Type: "file", Label: "a.go"})
	g.AddNode(&Node{ID: "n2", Type: "file", Label: "b.go"})

	g.AddEdge(&Edge{ID: "e1", Source: "n1", Target: "n2", Type: "imports"})
	g.AddEdge(&Edge{ID: "e2", Source: "n1", Target: "n2", Type: "calls"})

	imports := g.QueryEdges("imports")
	if len(imports) != 1 {
		t.Errorf("expected 1 imports edge, got %d", len(imports))
	}
}

func TestGraphStats(t *testing.T) {
	dir := t.TempDir()
	g := NewGraph(dir)

	g.AddNode(&Node{ID: "n1", Type: "file", Label: "a.go"})
	g.AddNode(&Node{ID: "n2", Type: "file", Label: "b.go"})
	g.AddEdge(&Edge{ID: "e1", Source: "n1", Target: "n2", Type: "imports"})

	stats := g.Stats()
	if stats.NodeCount != 2 {
		t.Errorf("expected 2 nodes, got %d", stats.NodeCount)
	}
	if stats.EdgeCount != 1 {
		t.Errorf("expected 1 edge, got %d", stats.EdgeCount)
	}
}

func TestGraphSaveLoad(t *testing.T) {
	dir := t.TempDir()
	g1 := NewGraph(dir)

	g1.AddNode(&Node{ID: "n1", Type: "file", Label: "main.go"})
	g1.AddNode(&Node{ID: "n2", Type: "symbol", Label: "main()"})
	g1.AddEdge(&Edge{ID: "e1", Source: "n1", Target: "n2", Type: "contains"})

	if err := g1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	g2 := NewGraph(dir)
	if err := g2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	node, ok := g2.GetNode("n1")
	if !ok {
		t.Fatal("node n1 not found after load")
	}
	if node.Label != "main.go" {
		t.Errorf("expected label main.go, got %s", node.Label)
	}

	edge, ok := g2.GetEdge("e1")
	if !ok {
		t.Fatal("edge e1 not found after load")
	}
	if edge.Type != "contains" {
		t.Errorf("expected type contains, got %s", edge.Type)
	}
}

func TestGraphDOTExport(t *testing.T) {
	dir := t.TempDir()
	g := NewGraph(dir)

	g.AddNode(&Node{ID: "n1", Type: "file", Label: "main.go"})
	g.AddNode(&Node{ID: "n2", Type: "symbol", Label: "main()"})
	g.AddEdge(&Edge{ID: "e1", Source: "n1", Target: "n2", Type: "contains"})

	dot := g.DOTExport()
	if dot == "" {
		t.Error("expected non-empty DOT output")
	}
	if !contains(dot, "digraph") {
		t.Error("expected 'digraph' in DOT output")
	}
}

func TestGraphLoadNoData(t *testing.T) {
	dir := t.TempDir()
	g := NewGraph(dir)
	if err := g.Load(); err != nil {
		t.Fatalf("load with no data: %v", err)
	}
}

func TestGraphEmptyNeighbors(t *testing.T) {
	dir := t.TempDir()
	g := NewGraph(dir)
	g.AddNode(&Node{ID: "n1", Type: "file", Label: "isolated.go"})

	neigh := g.Neighbors("n1")
	if len(neigh) != 0 {
		t.Errorf("expected 0 neighbors, got %d", len(neigh))
	}
}
