# bujigraph — Go port of graphify v0.5.4

Drop-in replacement for `graphify` CLI. Single static binary. No Python/pip.

## Goals

- Match graphify CLI surface so existing skill markdown works with `s/graphify/bujigraph/g`.
- Single static binary distribution. Cross-compile mac/linux/windows.
- Faster ingest via goroutine fan-out.
- Same outputs: `bujigraph-out/{graph.html, graph.json, GRAPH_REPORT.md, cache/}`.
- Same edge tags: `EXTRACTED` / `INFERRED` / `AMBIGUOUS`.

## CLI surface (parity targets)

```
bujigraph .                    # run on folder
bujigraph update               # incremental refresh
bujigraph clone <github-url>   # clone+graph
bujigraph merge-graphs a.json b.json -o merged.json
bujigraph install              # write skill files to ~/.claude etc.
bujigraph serve                # local viz server
bujigraph watch                # auto-refresh on file change
bujigraph wiki                 # markdown wiki export
```

Flags: `--out`, `--branch`, `--update`, `--no-llm`, `--ignore`, `--lang`, `--max-files`, `--workers`.

## Module map (Python → Go)

| Python (LOC) | Go target | Notes |
|---|---|---|
| `extract.py` (3506) | `internal/extract/` | tree-sitter-go bindings per lang. Biggest module. |
| `export.py` (1064) | `internal/export/` | HTML template + JSON marshal |
| `analyze.py` (540) | `internal/analyze/` | god-node + surprising-connection detection |
| `detect.py` (511) | `internal/detect/` | language/file-type detection |
| `serve.py` (373) | `internal/serve/` | net/http viz server |
| `ingest.py` (297) | `internal/ingest/` | file walk, dispatcher |
| `watch.py` (243) | `internal/watch/` | fsnotify |
| `security.py` (239) | `internal/security/` | SSRF guard, URL validate |
| `wiki.py` (227) | `internal/wiki/` | md export |
| `build.py` (234) | `internal/build/` | graph merge, shrink guard |
| `cache.py` (212) | `internal/cache/` | SHA256, split ast/semantic dirs |
| `report.py` (181) | `internal/export/report.go` | GRAPH_REPORT.md gen |
| `transcribe.py` (184) | `internal/transcribe/` | shell out to `whisper.cpp` |
| `cluster.py` (137) | `internal/cluster/` | Leiden — port or use `gonum` |
| `hooks.py` (237) | `internal/hooks/` | skill hook installer |
| `benchmark.py` (129) | `internal/benchmark/` | bench harness |
| `validate.py` (72) | `internal/security/validate.go` | merge with security |
| `__main__.py` (1514) | `cmd/bujigraph/` + `internal/cli/` | cobra commands |

Total: ~9.9k Python LOC → estimate 6-8k Go LOC.

## External deps

- `github.com/smacker/go-tree-sitter` + per-lang grammars (covers all 25 langs graphify supports)
- `github.com/spf13/cobra` — CLI
- `github.com/anthropics/anthropic-sdk-go` — subagent extraction calls
- `github.com/fsnotify/fsnotify` — watch
- `gonum.org/v1/gonum/graph` — graph primitives
- `github.com/sabhiram/go-gitignore` — `.bujigraphignore` parser
- Leiden: port reference C impl OR use community Go pkg if quality acceptable
- Whisper: shell out to `whisper.cpp` binary (optional, video/audio only)
- HTML viz: embed cytoscape.js static template via `embed.FS`

## Phasing

**Phase 1 — MVP (week 1)**
- Cobra skeleton, root cmd, `--version`
- File walk + `.bujigraphignore`
- AST extract for Go/Python/JS/TS (4 langs first)
- Graph build + JSON export with shrink guard
- SHA256 cache (split `cache/ast/`, `cache/semantic/`)
- `bujigraph install` writing skill files

**Phase 2 — LLM + viz (week 2)**
- Anthropic subagent extraction (parallel goroutines)
- HTML export with embedded cytoscape template
- `GRAPH_REPORT.md` generation
- Leiden clustering
- Remaining 21 tree-sitter languages

**Phase 3 — full parity (week 3)**
- `clone`, `merge-graphs`, `update`, `watch`, `serve`, `wiki`
- SSRF-safe `safe_fetch` (custom DialContext IP validation)
- Whisper transcribe via `whisper.cpp` subprocess
- PDF/docx ingest (use `github.com/ledongthuc/pdf` etc.)
- Skill hook auto-install for Claude Code v2.1.117+ (Bash matcher)

**Phase 4 — polish**
- Cross-compile release pipeline (GoReleaser)
- Homebrew tap
- Docs site
- Benchmark vs Python graphify

## Design notes

- **SSRF protection**: instead of monkey-patching `getaddrinfo`, use custom `net.Dialer.Control` that inspects the resolved IP per-connection. Cleaner than Python.
- **Subagent parallelism**: `errgroup` with semaphore sized to `--workers` (default = NumCPU).
- **Cache layout**: identical to graphify so users can migrate `cache/` from existing graphify-out.
- **Output dir**: default `bujigraph-out/`. Add `--out graphify-out` flag for backwards-compat.
- **Edge labels**: identical strings (`EXTRACTED`/`INFERRED`/`AMBIGUOUS`) so downstream consumers (skills, wiki) work unchanged.
- **Skill files**: copy graphify's `skill*.md` verbatim into `assets/skills/`, embed via `//go:embed`, swap binary name on install.

## Open questions

- Leiden quality: Python uses `graspologic`. Go alternatives may differ in modularity scores. Validate on test corpus.
- Tree-sitter grammar parity: not all 25 langs have published Go bindings. May need to vendor a few via `tree-sitter generate` + cgo wrapper.
- License: graphify is presumably MIT/Apache. Confirm before reusing prompts/templates verbatim.

## Repo location

`/Users/afzal/Projects/bujicoder/bujigraph/` — sibling to `bujicoder-enterprise/` and `bujicoder/`. Independent Go module: `github.com/TechnoAllianceAE/bujigraph`.
