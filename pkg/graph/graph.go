package graph

import "time"

type EdgeKind string

const (
	Extracted EdgeKind = "EXTRACTED"
	Inferred  EdgeKind = "INFERRED"
	Ambiguous EdgeKind = "AMBIGUOUS"
)

type Node struct {
	ID         string         `json:"id"`
	Label      string         `json:"label"`
	Type       string         `json:"type"`
	SourceFile string         `json:"source_file,omitempty"`
	StartLine  int            `json:"start_line,omitempty"`
	EndLine    int            `json:"end_line,omitempty"`
	Community  int            `json:"community,omitempty"`
	Attrs      map[string]any `json:"attrs,omitempty"`
}

type Edge struct {
	From       string         `json:"from"`
	To         string         `json:"to"`
	Relation   string         `json:"relation"`
	Kind       EdgeKind       `json:"kind"`
	Confidence float64        `json:"confidence,omitempty"`
	Attrs      map[string]any `json:"attrs,omitempty"`
}

type Graph struct {
	Version   string    `json:"version"`
	GeneratedAt time.Time `json:"generated_at"`
	Root      string    `json:"root"`
	Nodes     []Node    `json:"nodes"`
	Edges     []Edge    `json:"edges"`
}

func New(root string) *Graph {
	return &Graph{
		Version:     "0.1.0",
		GeneratedAt: time.Now().UTC(),
		Root:        root,
		Nodes:       []Node{},
		Edges:       []Edge{},
	}
}

func (g *Graph) AddNode(n Node) { g.Nodes = append(g.Nodes, n) }
func (g *Graph) AddEdge(e Edge) { g.Edges = append(g.Edges, e) }
