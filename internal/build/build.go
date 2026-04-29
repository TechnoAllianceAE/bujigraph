package build

import (
	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

type Builder struct {
	g     *graph.Graph
	nodes map[string]int
	edges map[string]struct{}
}

func New(root string) *Builder {
	return &Builder{
		g:     graph.New(root),
		nodes: map[string]int{},
		edges: map[string]struct{}{},
	}
}

func (b *Builder) Graph() *graph.Graph { return b.g }

func (b *Builder) AddNodes(ns []graph.Node) {
	for _, n := range ns {
		if idx, ok := b.nodes[n.ID]; ok {
			b.g.Nodes[idx] = mergeNode(b.g.Nodes[idx], n)
			continue
		}
		b.g.Nodes = append(b.g.Nodes, n)
		b.nodes[n.ID] = len(b.g.Nodes) - 1
	}
}

func (b *Builder) AddEdges(es []graph.Edge) {
	for _, e := range es {
		key := e.From + "→" + e.To + "::" + e.Relation
		if _, ok := b.edges[key]; ok {
			continue
		}
		b.edges[key] = struct{}{}
		b.g.Edges = append(b.g.Edges, e)
	}
}

func mergeNode(a, b graph.Node) graph.Node {
	if a.Label == "" {
		a.Label = b.Label
	}
	if a.Type == "" {
		a.Type = b.Type
	}
	if a.SourceFile == "" {
		a.SourceFile = b.SourceFile
	}
	if a.StartLine == 0 {
		a.StartLine = b.StartLine
	}
	if a.EndLine == 0 {
		a.EndLine = b.EndLine
	}
	if a.Attrs == nil {
		a.Attrs = map[string]any{}
	}
	for k, v := range b.Attrs {
		if _, exists := a.Attrs[k]; !exists {
			a.Attrs[k] = v
		}
	}
	return a
}
