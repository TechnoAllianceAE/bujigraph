package wiki

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

func Write(g *graph.Graph, dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	commByID := map[int][]graph.Node{}
	for _, n := range g.Nodes {
		commByID[n.Community] = append(commByID[n.Community], n)
	}

	outEdges := map[string][]graph.Edge{}
	inEdges := map[string][]graph.Edge{}
	for _, e := range g.Edges {
		outEdges[e.From] = append(outEdges[e.From], e)
		inEdges[e.To] = append(inEdges[e.To], e)
	}

	if err := writeIndex(g, commByID, filepath.Join(dir, "index.md")); err != nil {
		return err
	}

	for cid, nodes := range commByID {
		path := filepath.Join(dir, fmt.Sprintf("community-%d.md", cid))
		if err := writeCommunity(cid, nodes, outEdges, inEdges, path); err != nil {
			return err
		}
	}
	return nil
}

func writeIndex(g *graph.Graph, commByID map[int][]graph.Node, path string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s — Wiki\n\n", g.Root)
	fmt.Fprintf(&b, "Generated %s. %d nodes, %d edges, %d communities.\n\n",
		g.GeneratedAt.Format("2006-01-02 15:04 UTC"), len(g.Nodes), len(g.Edges), len(commByID))

	type pair struct {
		id, n int
	}
	var arr []pair
	for k, v := range commByID {
		arr = append(arr, pair{k, len(v)})
	}
	sort.Slice(arr, func(i, j int) bool { return arr[i].n > arr[j].n })

	fmt.Fprintf(&b, "## Communities\n\n")
	for _, p := range arr {
		samples := []string{}
		for i, n := range commByID[p.id] {
			if i >= 3 {
				break
			}
			samples = append(samples, n.Label)
		}
		fmt.Fprintf(&b, "- [Community %d](community-%d.md) — %d nodes — %s\n",
			p.id, p.id, p.n, strings.Join(samples, ", "))
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func writeCommunity(cid int, nodes []graph.Node, outE, inE map[string][]graph.Edge, path string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Community %d\n\n", cid)
	fmt.Fprintf(&b, "%d nodes.\n\n", len(nodes))

	sort.Slice(nodes, func(i, j int) bool { return nodes[i].Label < nodes[j].Label })

	for _, n := range nodes {
		fmt.Fprintf(&b, "## %s\n\n", n.Label)
		fmt.Fprintf(&b, "- **Type:** `%s`\n", n.Type)
		if n.SourceFile != "" {
			fmt.Fprintf(&b, "- **Source:** `%s`", n.SourceFile)
			if n.StartLine > 0 {
				fmt.Fprintf(&b, " (lines %d–%d)", n.StartLine, n.EndLine)
			}
			fmt.Fprintln(&b)
		}
		if outs := outE[n.ID]; len(outs) > 0 {
			fmt.Fprintf(&b, "- **Outgoing:** ")
			parts := []string{}
			for _, e := range outs {
				parts = append(parts, fmt.Sprintf("%s → `%s`", e.Relation, e.To))
			}
			fmt.Fprintln(&b, strings.Join(parts, ", "))
		}
		if ins := inE[n.ID]; len(ins) > 0 {
			fmt.Fprintf(&b, "- **Incoming:** ")
			parts := []string{}
			for _, e := range ins {
				parts = append(parts, fmt.Sprintf("`%s` —%s→", e.From, e.Relation))
			}
			fmt.Fprintln(&b, strings.Join(parts, ", "))
		}
		fmt.Fprintln(&b)
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}
