package query

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

func Load(path string) (*graph.Graph, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var g graph.Graph
	if err := json.Unmarshal(b, &g); err != nil {
		return nil, err
	}
	return &g, nil
}

// Find returns up to 8 nodes whose label or id contains the query, ranked by
// (exact match, prefix match, substring) and degree.
func Find(g *graph.Graph, q string) []graph.Node {
	if q == "" {
		return nil
	}
	deg := map[string]int{}
	for _, e := range g.Edges {
		deg[e.From]++
		deg[e.To]++
	}
	q = strings.ToLower(q)
	type scored struct {
		n     graph.Node
		score int
	}
	var hits []scored
	for _, n := range g.Nodes {
		l := strings.ToLower(n.Label)
		i := strings.ToLower(n.ID)
		s := 0
		switch {
		case l == q || i == q:
			s = 1000
		case strings.HasPrefix(l, q) || strings.HasPrefix(i, q):
			s = 500
		case strings.Contains(l, q) || strings.Contains(i, q):
			s = 100
		default:
			continue
		}
		s += deg[n.ID]
		hits = append(hits, scored{n, s})
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if len(hits) > 8 {
		hits = hits[:8]
	}
	out := make([]graph.Node, len(hits))
	for i, h := range hits {
		out[i] = h.n
	}
	return out
}

// Path runs BFS on the undirected projection between two nodes.
func Path(g *graph.Graph, fromQ, toQ string) ([]graph.Node, error) {
	froms := Find(g, fromQ)
	tos := Find(g, toQ)
	if len(froms) == 0 {
		return nil, fmt.Errorf("no node matches %q", fromQ)
	}
	if len(tos) == 0 {
		return nil, fmt.Errorf("no node matches %q", toQ)
	}
	from, to := froms[0], tos[0]
	if from.ID == to.ID {
		return []graph.Node{from}, nil
	}

	adj := map[string][]string{}
	for _, e := range g.Edges {
		adj[e.From] = append(adj[e.From], e.To)
		adj[e.To] = append(adj[e.To], e.From)
	}
	prev := map[string]string{from.ID: ""}
	queue := []string{from.ID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == to.ID {
			break
		}
		for _, nb := range adj[cur] {
			if _, ok := prev[nb]; ok {
				continue
			}
			prev[nb] = cur
			queue = append(queue, nb)
		}
	}
	if _, ok := prev[to.ID]; !ok {
		return nil, fmt.Errorf("no path between %s and %s", from.Label, to.Label)
	}
	idx := map[string]graph.Node{}
	for _, n := range g.Nodes {
		idx[n.ID] = n
	}
	var path []graph.Node
	for cur := to.ID; cur != ""; cur = prev[cur] {
		path = append([]graph.Node{idx[cur]}, path...)
	}
	return path, nil
}

// Explain returns the node and its 1-hop neighbors w/ relations.
type Neighbor struct {
	Direction string // "out" or "in"
	Relation  string
	Node      graph.Node
}

func Explain(g *graph.Graph, q string) (graph.Node, []Neighbor, error) {
	hits := Find(g, q)
	if len(hits) == 0 {
		return graph.Node{}, nil, fmt.Errorf("no node matches %q", q)
	}
	target := hits[0]
	idx := map[string]graph.Node{}
	for _, n := range g.Nodes {
		idx[n.ID] = n
	}
	var nbs []Neighbor
	for _, e := range g.Edges {
		if e.From == target.ID {
			if n, ok := idx[e.To]; ok {
				nbs = append(nbs, Neighbor{"out", e.Relation, n})
			}
		} else if e.To == target.ID {
			if n, ok := idx[e.From]; ok {
				nbs = append(nbs, Neighbor{"in", e.Relation, n})
			}
		}
	}
	return target, nbs, nil
}
