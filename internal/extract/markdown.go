package extract

import (
	"github.com/TechnoAllianceAE/bujigraph/internal/ingest"
)

// Markdown/text files don't have AST extractors registered — they're picked up
// by the LLM pass instead (see internal/llm). This file extends the lang map
// indirectly: ingest.Walk only adds files whose ext maps to a known lang. We
// add markdown/txt entries via init.

func init() {
	ingest.RegisterLang(".md", "markdown")
	ingest.RegisterLang(".markdown", "markdown")
	ingest.RegisterLang(".txt", "text")
	ingest.RegisterLang(".rst", "text")
}
