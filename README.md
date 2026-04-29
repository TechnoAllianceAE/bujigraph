# bujigraph

[![Release](https://img.shields.io/github/v/release/TechnoAllianceAE/bujigraph?include_prereleases)](https://github.com/TechnoAllianceAE/bujigraph/releases)
[![License](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![Go Reference](https://pkg.go.dev/badge/github.com/TechnoAllianceAE/bujigraph.svg)](https://pkg.go.dev/github.com/TechnoAllianceAE/bujigraph)

Go port of [graphify](https://github.com/safishamsi/graphify) v0.5.4. Build a queryable knowledge graph from any folder of code, docs, papers, or notes.

Single static binary. No Python, no pip, no venv. **~7× faster** than upstream graphify on AST-only runs (see [PARITY.md](PARITY.md)).

## What it does

```
bujigraph .
```

…walks files, extracts symbols via tree-sitter (16 languages), pulls concepts from markdown via Anthropic LLM, clusters with Louvain, and writes:

```
bujigraph-out/
├── graph.html       interactive viz — click nodes, search, filter by community
├── graph.json       queryable graph — query weeks later without re-reading
├── GRAPH_REPORT.md  god nodes, edge provenance, top communities
└── cache/           SHA256 cache split into ast/ and semantic/
```

Every edge is tagged `EXTRACTED` (found in source), `INFERRED` (reasonable inference), or `AMBIGUOUS` (flagged for review).

## Install

### Homebrew (planned)

```bash
brew install TechnoAllianceAE/tap/bujigraph
```

### Pre-built binary (Darwin / Linux × amd64 / arm64)

Grab from the [latest release](https://github.com/TechnoAllianceAE/bujigraph/releases/latest), unpack, drop into `$PATH`.

### From source

Requires Go 1.23+ and a C toolchain (tree-sitter is cgo).

```bash
git clone https://github.com/TechnoAllianceAE/bujigraph
cd bujigraph
make install        # → $GOPATH/bin/bujigraph
```

### Skill install (Claude Code, Gemini CLI, OpenCode, Cursor, Kiro, …)

```bash
bujigraph install --ide claude-code
```

Supported IDEs: `claude-code`, `gemini-cli`, `opencode`, `cursor`, `kiro`, `codex`, `copilot`, `aider`, `openclaw`, `droid`, `trae`, `trae-cn`, `hermes`, `antigravity`, `vscode`.

## Usage

```bash
# Build a graph
bujigraph run .                          # default
bujigraph run . --no-llm                 # AST only, deterministic, free
bujigraph run . --lang go,python,ts      # restrict languages
bujigraph run . --workers 16             # tune parallelism
bujigraph run . --cluster-resolution 1.5 # smaller, more communities

# Incremental refresh (cache hits skip work)
bujigraph update .

# Clone a public repo and graph it
bujigraph clone https://github.com/charmbracelet/bubbletea

# Combine graphs across repos
bujigraph merge-graphs a/graph.json b/graph.json -o merged.json

# Query an existing graph
bujigraph find "createBase2"
bujigraph explain "Foo.method"
bujigraph path "A" "B"

# Live mode
bujigraph watch .                        # auto-refresh on edits
bujigraph serve --port 8765              # local viz server

# Markdown wiki export
bujigraph wiki --in graph.json --out ./wiki
```

## Languages

AST extraction via tree-sitter for 16 languages:

Go, Python, JavaScript, TypeScript (including TSX), Rust, Java, Ruby, C, C++, C#, Kotlin, Scala, PHP, Swift, Lua, Elixir.

Markdown / plain-text files are extracted via LLM (Anthropic) into concept nodes when `ANTHROPIC_API_KEY` is set. Pass `--no-llm` to skip.

## `.bujigraphignore`

Add a `.bujigraphignore` file (gitignore syntax) at the root to exclude folders. A single root file works even when bujigraph is run on a subfolder.

```
node_modules/
vendor/
dist/
*.generated.go
```

## Output schema

`graph.json` is a JSON object:

```json
{
  "version": "0.1.0",
  "generated_at": "2026-04-29T08:12:00Z",
  "root": "my-repo",
  "nodes": [
    {"id": "func:foo.go:Bar", "label": "Bar", "type": "function",
     "source_file": "foo.go", "start_line": 10, "end_line": 25, "community": 3}
  ],
  "edges": [
    {"from": "...", "to": "...", "relation": "calls",
     "kind": "EXTRACTED", "confidence": 1.0}
  ]
}
```

Programmatic use: `import "github.com/TechnoAllianceAE/bujigraph/pkg/graph"`.

## How it differs from graphify

| | graphify | bujigraph |
|---|---|---|
| Runtime | Python + tree-sitter + claude subagents | Single static Go binary |
| Speed (1186-file monorepo) | 2.10s | 0.50s |
| Distribution | `pipx install graphifyy` | binary release |
| Languages | 25 | 16 |
| Community detection | Leiden via graspologic | Louvain via gonum |
| Call graph | Import-aware (precision) | Bare-name single-match (recall) |
| LLM extraction | Multi-subagent w/ tuned prompts | Single Haiku call per file |

See [PARITY.md](PARITY.md) for the detailed comparison and benchmark methodology.

## Layout

```
cmd/bujigraph/       binary entrypoint
internal/cli/        cobra commands
internal/extract/    tree-sitter AST extractors per language
internal/ingest/     file walk + .bujigraphignore parsing
internal/build/      graph merge, shrink guard, cross-file resolver
internal/cluster/    Louvain community detection (gonum)
internal/export/     graph.json / graph.html / GRAPH_REPORT.md writers
internal/cache/      SHA256 cache split into ast/ and semantic/
internal/llm/        Anthropic SDK extractor for markdown/text
internal/security/   SSRF-safe HTTP fetcher, URL validation
internal/hooks/      skill installer (15 IDEs)
internal/watch/      fsnotify auto-refresh
internal/serve/      local viz HTTP server
internal/wiki/       markdown wiki export
internal/query/      find / explain / path queries
internal/skill/      embedded skill markdown
pkg/graph/           public Node/Edge/Graph types
assets/              skill markdown + HTML viz template
```

## Status

**v0.1.0 — first release.** ~91% functional parity with graphify v0.5.4 on code-only AST workloads. Cross-file LLM extraction quality not yet benchmarked at scale. See [PLAN.md](PLAN.md) for roadmap.

## License

[MIT](LICENSE). graphify is also MIT — design heavily inspired by upstream; no source copied verbatim.
