package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/TechnoAllianceAE/bujigraph/internal/query"
	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

// toolDef mirrors the MCP tools/list schema entry.
type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func toolList() []toolDef {
	return []toolDef{
		{
			Name:        "bujigraph_find",
			Description: "Find up to N graph nodes whose label or id matches a query string. Ranked by exact match, prefix, substring, then degree.",
			InputSchema: schema(map[string]any{
				"query": stringField("Search term — node label or id substring."),
				"limit": intField("Max results (default 8)."),
			}, []string{"query"}),
		},
		{
			Name:        "bujigraph_explain",
			Description: "Return a node and its 1-hop neighbors with relations. Use to understand what a single concept connects to.",
			InputSchema: schema(map[string]any{
				"node":   stringField("Node label or id (substring match)."),
				"budget": intField("Token budget for response (default 1500)."),
			}, []string{"node"}),
		},
		{
			Name:        "bujigraph_path",
			Description: "Shortest BFS path between two named concepts on the undirected projection.",
			InputSchema: schema(map[string]any{
				"from": stringField("Source node label or id."),
				"to":   stringField("Target node label or id."),
			}, []string{"from", "to"}),
		},
		{
			Name:        "bujigraph_neighbors",
			Description: "BFS expansion from a node up to a given depth. Use for broad context.",
			InputSchema: schema(map[string]any{
				"node":   stringField("Starting node label or id."),
				"depth":  intField("BFS depth (default 2, max 4)."),
				"budget": intField("Token budget for response (default 2000)."),
			}, []string{"node"}),
		},
		{
			Name:        "bujigraph_query",
			Description: "Free-form question. Picks best matching nodes from the question terms, then BFS to depth 3 for context. Returns ranked subgraph.",
			InputSchema: schema(map[string]any{
				"question": stringField("Plain-language question."),
				"budget":   intField("Token budget for response (default 2000)."),
			}, []string{"question"}),
		},
		{
			Name:        "bujigraph_god_nodes",
			Description: "Top N most-connected nodes — the core abstractions of the codebase.",
			InputSchema: schema(map[string]any{
				"limit": intField("Number to return (default 10)."),
			}, nil),
		},
		{
			Name:        "bujigraph_stats",
			Description: "Graph metadata: node/edge counts, community count, last rebuild time.",
			InputSchema: schema(map[string]any{}, nil),
		},
	}
}

func schema(props map[string]any, required []string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	s := map[string]any{
		"type":       "object",
		"properties": props,
	}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func stringField(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func intField(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

// --- dispatch ---

type callParams struct {
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

func (s *Server) callTool(ctx context.Context, raw json.RawMessage) (any, error) {
	var p callParams
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("invalid params: %w", err)
	}
	g, err := s.graph()
	if err != nil {
		return nil, err
	}

	switch p.Name {
	case "bujigraph_find":
		return s.toolFind(g, p.Arguments)
	case "bujigraph_explain":
		return s.toolExplain(g, p.Arguments)
	case "bujigraph_path":
		return s.toolPath(g, p.Arguments)
	case "bujigraph_neighbors":
		return s.toolNeighbors(g, p.Arguments)
	case "bujigraph_query":
		return s.toolQuery(g, p.Arguments)
	case "bujigraph_god_nodes":
		return s.toolGodNodes(g, p.Arguments)
	case "bujigraph_stats":
		return s.toolStats(g)
	default:
		return nil, fmt.Errorf("unknown tool %q", p.Name)
	}
}

// toolResult wraps text content per MCP spec.
func toolResult(text string) map[string]any {
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": text},
		},
	}
}

func errorToolResult(err error) map[string]any {
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": "ERROR: " + err.Error()},
		},
		"isError": true,
	}
}

// --- handlers ---

func (s *Server) toolFind(g *graph.Graph, raw json.RawMessage) (any, error) {
	var args struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	_ = json.Unmarshal(raw, &args)
	if args.Query == "" {
		return nil, fmt.Errorf("query is required")
	}
	if args.Limit <= 0 {
		args.Limit = 8
	}
	hits := query.Find(g, args.Query)
	if len(hits) > args.Limit {
		hits = hits[:args.Limit]
	}
	if len(hits) == 0 {
		return toolResult(fmt.Sprintf("No nodes match %q.", args.Query)), nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d match(es) for %q:\n", len(hits), args.Query)
	for _, n := range hits {
		fmt.Fprintf(&b, "- %s [%s] %s", n.Label, n.Type, n.SourceFile)
		if n.StartLine > 0 {
			fmt.Fprintf(&b, ":%d", n.StartLine)
		}
		b.WriteByte('\n')
	}
	return toolResult(b.String()), nil
}

func (s *Server) toolExplain(g *graph.Graph, raw json.RawMessage) (any, error) {
	var args struct {
		Node   string `json:"node"`
		Budget int    `json:"budget"`
	}
	_ = json.Unmarshal(raw, &args)
	if args.Node == "" {
		return nil, fmt.Errorf("node is required")
	}
	if args.Budget <= 0 {
		args.Budget = 1500
	}
	target, nbs, err := query.Explain(g, args.Node)
	if err != nil {
		return nil, err
	}
	// Rank: outgoing first, then by relation alpha for deterministic output.
	sort.SliceStable(nbs, func(i, j int) bool {
		if nbs[i].Direction != nbs[j].Direction {
			return nbs[i].Direction == "out"
		}
		return nbs[i].Relation < nbs[j].Relation
	})

	var b strings.Builder
	fmt.Fprintf(&b, "NODE: %s [%s]\n", target.Label, target.Type)
	if target.SourceFile != "" {
		fmt.Fprintf(&b, "  source: %s", target.SourceFile)
		if target.StartLine > 0 {
			fmt.Fprintf(&b, " (lines %d–%d)", target.StartLine, target.EndLine)
		}
		b.WriteByte('\n')
	}
	if target.Community != 0 {
		fmt.Fprintf(&b, "  community: %d\n", target.Community)
	}
	fmt.Fprintf(&b, "  degree: %d\n\nNEIGHBORS:\n", len(nbs))
	for _, nb := range nbs {
		arrow := "->"
		if nb.Direction == "in" {
			arrow = "<-"
		}
		fmt.Fprintf(&b, "  %s %s %s [%s] (%s)\n", arrow, nb.Relation, nb.Node.Label, nb.Node.Type, nb.Node.SourceFile)
	}
	return toolResult(Truncate(b.String(), args.Budget)), nil
}

func (s *Server) toolPath(g *graph.Graph, raw json.RawMessage) (any, error) {
	var args struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	_ = json.Unmarshal(raw, &args)
	if args.From == "" || args.To == "" {
		return nil, fmt.Errorf("from and to are required")
	}
	path, err := query.Path(g, args.From, args.To)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Shortest path (%d hops):\n", len(path)-1)
	for i, n := range path {
		fmt.Fprintf(&b, "  %d. %s [%s] %s\n", i+1, n.Label, n.Type, n.SourceFile)
	}
	return toolResult(b.String()), nil
}

func (s *Server) toolNeighbors(g *graph.Graph, raw json.RawMessage) (any, error) {
	var args struct {
		Node   string `json:"node"`
		Depth  int    `json:"depth"`
		Budget int    `json:"budget"`
	}
	_ = json.Unmarshal(raw, &args)
	if args.Node == "" {
		return nil, fmt.Errorf("node is required")
	}
	if args.Depth <= 0 {
		args.Depth = 2
	}
	if args.Depth > 4 {
		args.Depth = 4
	}
	if args.Budget <= 0 {
		args.Budget = 2000
	}

	hits := query.Find(g, args.Node)
	if len(hits) == 0 {
		return nil, fmt.Errorf("no node matches %q", args.Node)
	}
	start := hits[0]

	adj := buildAdj(g)
	idx := nodeIndex(g)

	visited := map[string]int{start.ID: 0}
	queue := []string{start.ID}
	for len(queue) > 0 && depthOf(visited, queue[0]) < args.Depth {
		cur := queue[0]
		queue = queue[1:]
		for _, nb := range adj[cur] {
			if _, ok := visited[nb]; ok {
				continue
			}
			visited[nb] = visited[cur] + 1
			queue = append(queue, nb)
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "BFS depth %d from %s — %d nodes\n\n", args.Depth, start.Label, len(visited))
	// Deterministic order: by depth then label.
	type entry struct {
		id    string
		depth int
	}
	ents := make([]entry, 0, len(visited))
	for id, d := range visited {
		ents = append(ents, entry{id, d})
	}
	sort.Slice(ents, func(i, j int) bool {
		if ents[i].depth != ents[j].depth {
			return ents[i].depth < ents[j].depth
		}
		return idx[ents[i].id].Label < idx[ents[j].id].Label
	})
	for _, e := range ents {
		n := idx[e.id]
		fmt.Fprintf(&b, "  [d=%d] %s [%s] %s\n", e.depth, n.Label, n.Type, n.SourceFile)
	}
	return toolResult(Truncate(b.String(), args.Budget)), nil
}

func (s *Server) toolQuery(g *graph.Graph, raw json.RawMessage) (any, error) {
	var args struct {
		Question string `json:"question"`
		Budget   int    `json:"budget"`
	}
	_ = json.Unmarshal(raw, &args)
	if args.Question == "" {
		return nil, fmt.Errorf("question is required")
	}
	if args.Budget <= 0 {
		args.Budget = 2000
	}

	terms := termsOf(args.Question)
	if len(terms) == 0 {
		return nil, fmt.Errorf("question has no usable terms (>3 chars)")
	}

	// Score nodes by term overlap.
	type scored struct {
		n     graph.Node
		score int
	}
	var hits []scored
	for _, n := range g.Nodes {
		l := strings.ToLower(n.Label)
		score := 0
		for _, t := range terms {
			if strings.Contains(l, t) {
				score++
			}
		}
		if score > 0 {
			hits = append(hits, scored{n, score})
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	if len(hits) > 3 {
		hits = hits[:3]
	}
	if len(hits) == 0 {
		return toolResult(fmt.Sprintf("No nodes match question terms: %v", terms)), nil
	}

	adj := buildAdj(g)
	idx := nodeIndex(g)
	visited := map[string]int{}
	for _, h := range hits {
		visited[h.n.ID] = 0
	}
	frontier := make([]string, 0, len(hits))
	for _, h := range hits {
		frontier = append(frontier, h.n.ID)
	}
	for d := 0; d < 3 && len(frontier) > 0; d++ {
		var next []string
		for _, cur := range frontier {
			for _, nb := range adj[cur] {
				if _, ok := visited[nb]; ok {
					continue
				}
				visited[nb] = d + 1
				next = append(next, nb)
			}
		}
		frontier = next
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Question: %s\n", args.Question)
	fmt.Fprintf(&b, "Start nodes: ")
	for i, h := range hits {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(h.n.Label)
	}
	fmt.Fprintf(&b, "\nSubgraph: %d nodes\n\nNODES:\n", len(visited))

	type entry struct {
		id    string
		depth int
	}
	ents := make([]entry, 0, len(visited))
	for id, d := range visited {
		ents = append(ents, entry{id, d})
	}
	sort.Slice(ents, func(i, j int) bool {
		if ents[i].depth != ents[j].depth {
			return ents[i].depth < ents[j].depth
		}
		return idx[ents[i].id].Label < idx[ents[j].id].Label
	})
	for _, e := range ents {
		n := idx[e.id]
		fmt.Fprintf(&b, "  [d=%d] %s [%s] %s\n", e.depth, n.Label, n.Type, n.SourceFile)
	}
	b.WriteString("\nEDGES:\n")
	for _, e := range g.Edges {
		_, fromIn := visited[e.From]
		_, toIn := visited[e.To]
		if !fromIn || !toIn {
			continue
		}
		fmt.Fprintf(&b, "  %s --%s [%s]--> %s\n", idx[e.From].Label, e.Relation, e.Kind, idx[e.To].Label)
	}
	return toolResult(Truncate(b.String(), args.Budget)), nil
}

func (s *Server) toolGodNodes(g *graph.Graph, raw json.RawMessage) (any, error) {
	var args struct {
		Limit int `json:"limit"`
	}
	_ = json.Unmarshal(raw, &args)
	if args.Limit <= 0 {
		args.Limit = 10
	}
	deg := map[string]int{}
	for _, e := range g.Edges {
		deg[e.From]++
		deg[e.To]++
	}
	idx := nodeIndex(g)
	type entry struct {
		id  string
		deg int
	}
	ents := make([]entry, 0, len(deg))
	for id, d := range deg {
		ents = append(ents, entry{id, d})
	}
	sort.Slice(ents, func(i, j int) bool { return ents[i].deg > ents[j].deg })
	if len(ents) > args.Limit {
		ents = ents[:args.Limit]
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Top %d most-connected nodes:\n", len(ents))
	for i, e := range ents {
		n := idx[e.id]
		fmt.Fprintf(&b, "%2d. %s — %d edges [%s] %s\n", i+1, n.Label, e.deg, n.Type, n.SourceFile)
	}
	return toolResult(b.String()), nil
}

func (s *Server) toolStats(g *graph.Graph) (any, error) {
	communities := map[int]struct{}{}
	for _, n := range g.Nodes {
		communities[n.Community] = struct{}{}
	}
	kinds := map[graph.EdgeKind]int{}
	for _, e := range g.Edges {
		kinds[e.Kind]++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Graph: %s\n", g.Root)
	fmt.Fprintf(&b, "  generated: %s\n", g.GeneratedAt.Format("2006-01-02 15:04:05 MST"))
	fmt.Fprintf(&b, "  nodes: %d\n", len(g.Nodes))
	fmt.Fprintf(&b, "  edges: %d\n", len(g.Edges))
	fmt.Fprintf(&b, "  communities: %d\n", len(communities))
	fmt.Fprintf(&b, "  edge kinds: EXTRACTED=%d INFERRED=%d AMBIGUOUS=%d\n",
		kinds[graph.Extracted], kinds[graph.Inferred], kinds[graph.Ambiguous])
	return toolResult(b.String()), nil
}

// --- helpers ---

func buildAdj(g *graph.Graph) map[string][]string {
	adj := map[string][]string{}
	for _, e := range g.Edges {
		adj[e.From] = append(adj[e.From], e.To)
		adj[e.To] = append(adj[e.To], e.From)
	}
	return adj
}

func nodeIndex(g *graph.Graph) map[string]graph.Node {
	idx := make(map[string]graph.Node, len(g.Nodes))
	for _, n := range g.Nodes {
		idx[n.ID] = n
	}
	return idx
}

func depthOf(visited map[string]int, id string) int {
	d, ok := visited[id]
	if !ok {
		return 0
	}
	return d
}

func termsOf(q string) []string {
	var out []string
	for _, t := range strings.Fields(strings.ToLower(q)) {
		t = strings.Trim(t, ".,!?;:'\"()[]{}<>")
		if len(t) > 3 {
			out = append(out, t)
		}
	}
	return out
}
