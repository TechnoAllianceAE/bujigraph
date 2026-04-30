package build

import (
	"path"
	"strings"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

// ResolveCrossFile rewrites edges with relation == "unresolved_call" to
// concrete `calls` edges by looking up the callee name in a global symbol
// table built from all node labels.
//
// Resolution precedence (most specific wins):
//  1. Single same-package match (caller and candidate share a directory).
//  2. Single global match across the corpus.
//  3. Otherwise drop. Multi-match without same-package disambiguation is
//     dropped because bare-name resolution on common method names
//     (toString, map, get, …) is wrong more often than right.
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

	// Index nodes by ID so we can read SourceFile during resolution.
	idx := make(map[string]graph.Node, len(g.Nodes))
	byName := map[string][]string{}
	for _, n := range g.Nodes {
		idx[n.ID] = n
		switch n.Type {
		case "function", "method", "class", "interface", "type", "struct":
			byName[n.Label] = append(byName[n.Label], n.ID)
			if dot := strings.LastIndexByte(n.Label, '.'); dot > 0 {
				byName[n.Label[dot+1:]] = append(byName[n.Label[dot+1:]], n.ID)
			}
		}
	}

	out := make([]graph.Edge, 0, len(g.Edges))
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
			continue
		}
		name := strings.TrimPrefix(e.To, "name:")
		matches := byName[name]
		if len(matches) == 0 {
			continue
		}

		to, kind := pickMatch(matches, idx, idx[e.From])
		if to == "" || to == e.From {
			continue
		}
		ck := e.From + "→" + to + "::calls"
		if seen[ck] {
			continue
		}
		seen[ck] = true
		out = append(out, graph.Edge{
			From: e.From, To: to, Relation: "calls", Kind: kind,
		})
	}
	g.Edges = out
}

// pickMatch chooses among candidate node IDs given the caller's location.
// Returns the chosen ID and the edge kind to attach. Empty ID means no
// confident pick — caller drops the edge.
func pickMatch(candidates []string, idx map[string]graph.Node, caller graph.Node) (string, graph.EdgeKind) {
	if len(candidates) == 1 {
		return candidates[0], graph.Inferred
	}
	// Prefer same-package (same directory) matches when caller's path is known.
	if caller.SourceFile != "" {
		callerDir := path.Dir(caller.SourceFile)
		var samePkg []string
		for _, id := range candidates {
			if path.Dir(idx[id].SourceFile) == callerDir {
				samePkg = append(samePkg, id)
			}
		}
		if len(samePkg) == 1 {
			return samePkg[0], graph.Inferred
		}
	}
	// Multi-match without disambiguation = noise. Drop.
	return "", graph.Inferred
}
