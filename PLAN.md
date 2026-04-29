# bujigraph — roadmap

Go port of [graphify](https://github.com/safishamsi/graphify) v0.5.4. Tracks shipped phases and what's next.

## Status: v0.1.0 shipped (Phase 4 complete)

~91% functional parity with graphify v0.5.4 on code-only AST workloads. Benchmark + methodology in [PARITY.md](PARITY.md).

## Goals

- Match graphify CLI surface so existing skill markdown works with `s/graphify/bujigraph/g`.
- Single static binary distribution.
- Faster ingest via goroutine fan-out.
- Same output dir layout: `bujigraph-out/{graph.html, graph.json, GRAPH_REPORT.md, cache/ast, cache/semantic}`.
- Same edge tags: `EXTRACTED` / `INFERRED` / `AMBIGUOUS`.

## Shipped phases

### Phase 1 — MVP ✅
- Cobra skeleton, 8 commands wired
- File walk + `.bujigraphignore` (gitignore syntax)
- AST extract for Go, Python, JavaScript, TypeScript
- Graph build + JSON export with shrink guard
- SHA256 cache split into `cache/ast/` and `cache/semantic/` (matches graphify v0.5.3 layout)
- `bujigraph install` writing skill files

### Phase 2 — LLM + viz ✅
- Anthropic SDK extractor for markdown/text → concept nodes
- HTML viz from embedded cytoscape.js template
- `GRAPH_REPORT.md` generator (god nodes, top communities, edge provenance)
- Louvain community detection via gonum
- 5 more extractors via generic walker: Rust, Java, Ruby, C, C++

### Phase 3 — full CLI parity ✅
- `clone`, `merge-graphs`, `update`, `watch`, `serve`, `wiki` commands
- SSRF-safe `safe_fetch` using `net.Dialer.Control` for per-connection IP validation
- 7 more extractors: C#, Kotlin, Scala, PHP, Swift, Lua, Elixir (16 langs total)

### Phase 4 — gap closure + release ✅
- TS/JS arrow function + lexical declaration detection (`const x = () => ...`)
- Same-file call graph for Go, JS/TS, Python (function/method/class/arrow → callee)
- Cross-file call resolution (`internal/build/resolve.go`): single-match promotion to `INFERRED` calls edge
- Class → method edge tagging (was generic `defines`)
- `--cluster-resolution` flag for Louvain granularity
- Query CLI: `find`, `explain`, `path`
- Skill installer matrix: 15 IDEs (Claude Code, Gemini CLI, OpenCode, Cursor, Kiro, Codex, Copilot, Aider, OpenClaw, Factory Droid, Trae, Trae-CN, Hermes, Antigravity, VS Code)
- `.goreleaser.yaml` for Darwin + Linux × amd64/arm64

## Open work

### Phase 5 — quality + breadth (v0.2.x)

**Closing precision gap on call graph (target ~95% match w/ graphify):**
- Import-aware resolution for TS/JS: parse import statements, build alias → file map, restrict cross-file matches to imported names.
- Go: same-package symbol table to avoid bare-name fanout across modules.
- Python: `from X import Y` resolution.

**LLM extraction quality:**
- Tune subagent prompts per file-type (README vs PRD vs design doc vs paper).
- Parallel multi-pass extraction for long docs.
- Concept-similarity edge inference across files (graphify's `semantically_similar_to`).

**Multimodal ingest:**
- PDF via `github.com/ledongthuc/pdf` or `unipdf`.
- DOCX via `github.com/lukasjarosch/go-docx`.
- Image OCR + caption (gemini-2.5-flash or claude vision).
- Audio/video transcription via `whisper.cpp` subprocess.

**Remaining languages (graphify ships 25, bujigraph has 16):**
- Zig, PowerShell, Objective-C, Julia, Verilog, SystemVerilog, Vue, Svelte, Dart.

### Phase 6 — ecosystem (v1.0)

- Homebrew tap (`TechnoAllianceAE/tap`)
- `npm`/`pip` shim packages that wrap the binary
- Docs site at `bujigraph.dev`
- `bujigraph query "<question>"` BFS w/ token budget (graphify parity)
- `bujigraph save-result` Q&A memory loop (graphify parity)
- `bujigraph benchmark` token-reduction harness (graphify parity)
- `bujigraph add <url>` URL ingest with safe_fetch
- Git hooks installer (post-commit/post-checkout) like graphify
- BeforeTool plugins for OpenCode, Gemini CLI matching graphify hooks
- MCP server exposing `find`/`explain`/`path` as tools

### Phase 7 — engineering polish

- Unit tests on extractors with fixture corpora per language
- Fuzzing on tree-sitter parsers + JSON shrink guard
- Property tests on cache invariants
- Benchmark suite vs graphify on a fixed corpus, regression-check in CI
- Windows support (MinGW for cgo or pure-Go tree-sitter alternative)
- Profile + tighten allocation hot paths in extractor walks

## Design notes

- **SSRF**: `net.Dialer.Control` re-validates IP at connect time, defeating DNS rebinding cleanly without the monkey-patch graphify uses on `getaddrinfo`.
- **Subagent parallelism**: bounded worker pool sized to `--workers` (default `NumCPU`).
- **Cache layout**: identical to graphify so users can migrate `cache/` from existing `graphify-out/`.
- **Edge labels**: identical strings (`EXTRACTED`/`INFERRED`/`AMBIGUOUS`) so downstream consumers (skills, wiki) work unchanged.
- **Cross-file resolution**: bare-name single-match. Trades precision for recall vs graphify's import-aware approach. To be tightened in Phase 5.

## Repo

- Code: https://github.com/TechnoAllianceAE/bujigraph
- License: MIT (graphify upstream is also MIT)
- Module: `github.com/TechnoAllianceAE/bujigraph`
- Workspace location: `/Users/afzal/Projects/bujicoder/bujigraph/` (sibling to `bujicoder-enterprise/` and `bujicoder/` OSS CLI)
