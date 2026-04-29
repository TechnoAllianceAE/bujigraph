package build

import (
	"encoding/json"
	"os"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

func MergeFiles(paths []string, root string) (*graph.Graph, error) {
	b := New(root)
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		var g graph.Graph
		if err := json.Unmarshal(raw, &g); err != nil {
			return nil, err
		}
		for i := range g.Nodes {
			n := g.Nodes[i]
			if n.Attrs == nil {
				n.Attrs = map[string]any{}
			}
			n.Attrs["source_repo"] = g.Root
			g.Nodes[i] = n
		}
		b.AddNodes(g.Nodes)
		b.AddEdges(g.Edges)
	}
	return b.Graph(), nil
}
