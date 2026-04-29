package export

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

func WriteJSON(g *graph.Graph, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(g); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := shrinkGuard(path, tmp, len(g.Nodes), len(g.Edges)); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

func shrinkGuard(existing, candidate string, newNodes, newEdges int) error {
	b, err := os.ReadFile(existing)
	if err != nil {
		return nil
	}
	var prev graph.Graph
	if err := json.Unmarshal(b, &prev); err != nil {
		return nil
	}
	if newNodes < len(prev.Nodes) || newEdges < len(prev.Edges) {
		return fmt.Errorf("shrink guard: refusing to overwrite (was %d nodes/%d edges, now %d/%d)",
			len(prev.Nodes), len(prev.Edges), newNodes, newEdges)
	}
	return nil
}
