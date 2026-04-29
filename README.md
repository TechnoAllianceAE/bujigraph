# bujigraph

Go port of [graphify](https://github.com/safishamsi/graphify). Single static binary. No Python.

Build a queryable knowledge graph from any folder of code, docs, papers, images, or videos.

## Status

Phase 1 (MVP) — in progress. Cobra skeleton wired, modules stubbed. See [PLAN.md](PLAN.md).

## Build

```bash
make build           # → bin/bujigraph
make install         # → $GOPATH/bin/bujigraph
make run ARGS=". --no-llm"
```

## Layout

```
cmd/bujigraph/       binary entrypoint
internal/cli/        cobra commands
internal/extract/    AST extraction (tree-sitter)
internal/ingest/     file walk + dispatcher
internal/build/      graph merge + shrink guard
internal/cluster/    Leiden community detection
internal/export/     graph.json / graph.html / GRAPH_REPORT.md
internal/cache/      SHA256 cache (ast/, semantic/)
internal/security/   SSRF-safe HTTP, URL validation
internal/transcribe/ whisper.cpp shell-out
internal/hooks/      skill hook installer
internal/watch/      fsnotify auto-refresh
internal/serve/      local viz server
internal/wiki/       markdown wiki export
internal/skill/      embedded skill files
pkg/graph/           public graph types
assets/skills/       skill markdown (//go:embed)
assets/templates/    HTML viz template (//go:embed)
```

## CLI parity targets

```
bujigraph .
bujigraph update
bujigraph clone <github-url>
bujigraph merge-graphs a.json b.json -o merged.json
bujigraph install --ide claude-code
bujigraph serve
bujigraph watch
bujigraph wiki
```

## Outputs

```
bujigraph-out/
├── graph.html       interactive graph
├── graph.json       persistent graph
├── GRAPH_REPORT.md  god nodes, surprising connections
└── cache/           SHA256 cache
    ├── ast/
    └── semantic/
```

## License

TBD — pending check on graphify upstream license.
