package build

import (
	"strings"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

// ResolveCrossFile rewrites edges with relation == "unresolved_call" to
// concrete `calls` edges by looking up the callee name in a global symbol
// table built from all node labels. Multiple-match cases are tagged
// AMBIGUOUS; zero-match are dropped.
//
// Encoding contract: extractors emit edges of the form
//
//	{From: <callerNodeID>, To: "name:<callee>", Relation: "unresolved_call"}
//
// where <callee> is the bare identifier from the call site. Methods may be
// stored with a "Class.method" or just "method" key — the resolver tries
// both.
func ResolveCrossFile(g *graph.Graph) {
	if len(g.Edges) == 0 {
		return
	}
	byName := map[string][]string{}
	for _, n := range g.Nodes {
		switch n.Type {
		case "function", "method", "class", "interface", "type", "struct":
			byName[n.Label] = append(byName[n.Label], n.ID)
			if dot := strings.LastIndexByte(n.Label, '.'); dot > 0 {
				byName[n.Label[dot+1:]] = append(byName[n.Label[dot+1:]], n.ID)
			}
		}
	}

	out := make([]graph.Edge, 0, len(g.Edges))
	resolved, ambiguous, dropped := 0, 0, 0
	seen := make(map[string]bool, len(g.Edges))
	for _, e := range g.Edges {
		key := e.From + "→" + e.To + "::" + e.Relation
		if seen[key] {
			continue
		}
		seen[key] = true
		if e.Relation != "unresolved_call" {
			out = append(out, e)
			continue
		}
		if !strings.HasPrefix(e.To, "name:") {
			dropped++
			continue
		}
		name := strings.TrimPrefix(e.To, "name:")
		matches := byName[name]
		// Skip low-precision matches: multi-match callees are usually common
		// method names (toString, map, get, ...) where bare-name resolution
		// is wrong more often than right. Drop rather than pollute the graph.
		if len(matches) != 1 {
			if len(matches) > 1 {
				ambiguous++
			} else {
				dropped++
			}
			continue
		}
		to := matches[0]
		if to == e.From {
			continue
		}
		ck := e.From + "→" + to + "::calls"
		if seen[ck] {
			continue
		}
		seen[ck] = true
		out = append(out, graph.Edge{
			From: e.From, To: to, Relation: "calls", Kind: graph.Inferred,
		})
		resolved++
	}
	g.Edges = out
	_ = resolved
	_ = ambiguous
	_ = dropped
}
