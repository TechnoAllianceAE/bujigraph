package extract

import (
	"github.com/TechnoAllianceAE/bujigraph/internal/ingest"
	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

type Extractor interface {
	Lang() string
	Extract(file ingest.File, src []byte) ([]graph.Node, []graph.Edge, error)
}

var registry = map[string]Extractor{}

func Register(e Extractor) { registry[e.Lang()] = e }

func For(lang string) (Extractor, bool) {
	e, ok := registry[lang]
	return e, ok
}
