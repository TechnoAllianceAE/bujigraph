package export

import (
	_ "embed"
	"encoding/json"
	"html/template"
	"os"
	"path/filepath"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

//go:embed templates/graph.html
var htmlTemplate string

type htmlData struct {
	Root      string
	NodeCount int
	EdgeCount int
	GraphJSON template.JS
}

func WriteHTML(g *graph.Graph, path string) error {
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
