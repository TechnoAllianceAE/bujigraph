package export

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

func WriteReport(g *graph.Graph, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Graph Report — %s\n\n", g.Root)
	fmt.Fprintf(&b, "_Generated %s_\n\n", g.GeneratedAt.Format("2006-01-02 15:04 UTC"))

	fmt.Fprintf(&b, "## Summary\n\n")
	fmt.Fprintf(&b, "- Nodes: **%d**\n", len(g.Nodes))
	fmt.Fprintf(&b, "- Edges: **%d**\n", len(g.Edges))
	communities := map[int]int{}
	for _, n := range g.Nodes {
		if n.Community > 0 {
			communities[n.Community]++
		}
	}
	fmt.Fprintf(&b, "- Communities: **%d**\n\n", len(communities))

	typeCount := map[string]int{}
	for _, n := range g.Nodes {
		typeCount[n.Type]++
	}
	fmt.Fprintf(&b, "## Node Types\n\n")
	fmt.Fprintf(&b, "| Type | Count |\n|---|---|\n")
	for _, p := range topPairs(typeCount, 0) {
		fmt.Fprintf(&b, "| %s | %d |\n", p.k, p.v)
	}
	fmt.Fprintln(&b)

	relCount := map[string]int{}
	kindCount := map[string]int{}
	for _, e := range g.Edges {
		relCount[e.Relation]++
		kindCount[string(e.Kind)]++
	}
	fmt.Fprintf(&b, "## Edge Relations\n\n")
	fmt.Fprintf(&b, "| Relation | Count |\n|---|---|\n")
	for _, p := range topPairs(relCount, 20) {
		fmt.Fprintf(&b, "| %s | %d |\n", p.k, p.v)
	}
	fmt.Fprintln(&b)

	fmt.Fprintf(&b, "## Edge Provenance\n\n")
	fmt.Fprintf(&b, "| Kind | Count |\n|---|---|\n")
	for _, p := range topPairs(kindCount, 0) {
		fmt.Fprintf(&b, "| %s | %d |\n", p.k, p.v)
	}
	fmt.Fprintln(&b)

	deg := map[string]int{}
	for _, e := range g.Edges {
		deg[e.From]++
		deg[e.To]++
	}
	fmt.Fprintf(&b, "## God Nodes (top 15 by degree)\n\n")
	fmt.Fprintf(&b, "| Node | Type | Degree | Source |\n|---|---|---|---|\n")
	for _, p := range topPairs(deg, 15) {
		n := findNode(g, p.k)
		if n == nil {
			continue
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %s |\n", n.Label, n.Type, p.v, n.SourceFile)
	}
	fmt.Fprintln(&b)

	if len(communities) > 0 {
		fmt.Fprintf(&b, "## Communities (top 10 by size)\n\n")
		fmt.Fprintf(&b, "| Community | Size | Sample nodes |\n|---|---|---|\n")
		type cs struct {
			id, n int
		}
		var arr []cs
		for k, v := range communities {
			arr = append(arr, cs{k, v})
		}
		sort.Slice(arr, func(i, j int) bool { return arr[i].n > arr[j].n })
		if len(arr) > 10 {
			arr = arr[:10]
		}
		for _, c := range arr {
			samples := []string{}
			for _, n := range g.Nodes {
				if n.Community == c.id {
					samples = append(samples, n.Label)
					if len(samples) >= 3 {
						break
					}
				}
			}
			fmt.Fprintf(&b, "| %d | %d | %s |\n", c.id, c.n, strings.Join(samples, ", "))
		}
		fmt.Fprintln(&b)
	}

	return os.WriteFile(path, []byte(b.String()), 0o644)
}

type pair struct {
	k string
	v int
}

func topPairs(m map[string]int, limit int) []pair {
	out := make([]pair, 0, len(m))
	for k, v := range m {
		out = append(out, pair{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].v != out[j].v {
			return out[i].v > out[j].v
		}
		return out[i].k < out[j].k
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func findNode(g *graph.Graph, id string) *graph.Node {
	for i := range g.Nodes {
		if g.Nodes[i].ID == id {
			return &g.Nodes[i]
		}
	}
	return nil
}
