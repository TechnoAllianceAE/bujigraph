package cluster

import (
	"math/rand/v2"

	gn "gonum.org/v1/gonum/graph"
	"gonum.org/v1/gonum/graph/community"
	"gonum.org/v1/gonum/graph/simple"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

// Detect runs Louvain (gonum) on the graph and writes a community ID to each
// node. Louvain is Leiden's predecessor — close enough for v0.1; swap later.
func Detect(g *graph.Graph, resolution float64) {
	if len(g.Nodes) == 0 {
		return
	}
	if resolution <= 0 {
		resolution = 1.0
	}

	idx := make(map[string]int64, len(g.Nodes))
	ug := simple.NewUndirectedGraph()
	for i, n := range g.Nodes {
		id := int64(i + 1)
		idx[n.ID] = id
		ug.AddNode(simple.Node(id))
	}
	for _, e := range g.Edges {
		f, ok1 := idx[e.From]
		t, ok2 := idx[e.To]
		if !ok1 || !ok2 || f == t {
			continue
		}
		if ug.HasEdgeBetween(f, t) {
			continue
		}
		ug.SetEdge(simple.Edge{F: simple.Node(f), T: simple.Node(t)})
	}

	src := rand.NewPCG(42, 7)
	reduced := community.Modularize(ug, resolution, src)
	for cid, comm := range reduced.Communities() {
		for _, member := range comm {
			i := nodeIndex(g, member)
			if i >= 0 {
				g.Nodes[i].Community = cid + 1
			}
		}
	}
}

func nodeIndex(g *graph.Graph, n gn.Node) int {
	wantID := n.ID()
	pos := int(wantID) - 1
	if pos >= 0 && pos < len(g.Nodes) {
		return pos
	}
	return -1
}
