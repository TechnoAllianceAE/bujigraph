package export

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

//go:embed templates/graph.html
var htmlTemplate string

// MaxNodesForViz mirrors graphify's MAX_NODES_FOR_VIZ. Beyond this, vis-network
// becomes unreadable on a typical screen; WriteHTML returns ErrTooManyNodes.
const MaxNodesForViz = 5000

// ErrTooManyNodes is returned by WriteHTML when len(g.Nodes) > MaxNodesForViz.
type ErrTooManyNodes struct {
	Nodes int
	Limit int
}

func (e *ErrTooManyNodes) Error() string {
	return fmt.Sprintf("graph has %d nodes — too large for HTML viz (limit %d). Use --no-html or reduce input size.", e.Nodes, e.Limit)
}

type htmlData struct {
	Root      string
	NodeCount int
	EdgeCount int
	GraphJSON template.JS
}

func WriteHTML(g *graph.Graph, path string) error {
	if len(g.Nodes) > MaxNodesForViz {
		return &ErrTooManyNodes{Nodes: len(g.Nodes), Limit: MaxNodesForViz}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(g)
	if err != nil {
		return err
	}
	tpl, err := template.New("graph").Parse(htmlTemplate)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return tpl.Execute(f, htmlData{
		Root:      g.Root,
		NodeCount: len(g.Nodes),
		EdgeCount: len(g.Edges),
		GraphJSON: template.JS(raw),
	})
}
