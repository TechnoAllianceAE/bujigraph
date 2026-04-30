# bujigraph — roadmap

Go port of [graphify](https://github.com/safishamsi/graphify) v0.5.4. Tracks shipped phases and what's next.

## Status: v0.2.0 candidate (Phase 5a + Phase 6 MCP shipped)

~96 % functional parity with graphify v0.5.4. Now BEATS graphify on call-graph EXTRACTED-confidence ratio across all three core languages (TS 57 % vs 28 %, Py 86 % vs 37 %, Go 61 % vs 48 %). Benchmark + methodology in [PARITY.md](PARITY.md).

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

### Phase 5a — call-graph precision ✅ (v0.2.0 candidate)
- **5a-1** Same-package preference for ambiguous bare-name matches (`c1dc08c`). Eliminates ~80 % of cross-package false positives without schema change.
- **5a-2-α** TS/JS import-aware resolver (`9f89cd8` + `dd8de6e`). Parses default / namespace / named / aliased imports; per-file alias → remote → source map stored on file node Attrs. Resolver scopes lookups to imported files. Handles `import { foo, bar as renamed } from "./util"`.
- **5a-2-β** Python `from X import Y` resolver (`5c7dd62`). Captures dotted, relative (`from .pkg`, `from ..pkg`), and aliased imports. Same Attrs shape as JS so resolver path is shared. Path resolution adds `.py` and `__init__.py` candidates plus corpus-wide suffix search for absolute dotted imports.
- **5a-2-γ** Go import-aware resolver (`e3582b9`). Captures package-alias → import-path map. Call extraction preserves `pkg.Func` operand on unresolved edges. Resolver scopes candidates to source-file dirs whose tail matches the import path. Skips `_` and `.` imports.

Result: bujigraph beats graphify on EXTRACTED ratio in every corpus tested. Bigger lifts than expected on Python (2.32×) and TS (1.95×); modest on Go (1.27×) since graphify already had decent Go handling.

### Phase 6 (partial) — agent ecosystem ✅
- **MCP stdio server** (`cfc6bb1`). `bujigraph mcp --graph <path>` exposes 7 tools: `bujigraph_find`, `bujigraph_explain`, `bujigraph_path`, `bujigraph_neighbors`, `bujigraph_query`, `bujigraph_god_nodes`, `bujigraph_stats`. Hot-reloads via fsnotify when graph.json is rewritten. JSON-RPC 2.0, MCP spec 2024-11-05.
- **Auto-wiring per IDE** (`cfc6bb1`). `bujigraph install --ide <name> --with-mcp` registers the server in:
  - Claude Code (`~/.claude.json`, prefers `claude mcp add` if CLI present)
  - Codex (`~/.codex/config.toml`, hand-rolled TOML upsert)
  - Cursor (`~/.cursor/mcp.json`)
  - Gemini CLI (`~/.gemini/settings.json`)
  - Idempotent — re-runs replace bujigraph entry without disturbing other servers.

## Open work

### Phase 5b — LLM extraction quality (next, ~1 day)

- Tune subagent prompts per file-type (README vs PRD vs design doc vs paper). Currently a single prompt for all docs.
- Parallel multi-pass extraction for long docs (>20k tokens).
- Concept-similarity edge inference across files (graphify's `semantically_similar_to`). Best done after the per-type prompts since both share the LLM dispatch path.

### Phase 5c — multimodal ingest

- PDF via `github.com/ledongthuc/pdf` or `unipdf`.
- DOCX via `github.com/lukasjarosch/go-docx`.
- Image OCR + caption (Claude vision via Anthropic SDK already imported).
- Audio/video transcription via `whisper.cpp` subprocess.

### Phase 5d — remaining languages (graphify ships 25, bujigraph has 16)

- Zig, PowerShell, Objective-C, Julia, Verilog, SystemVerilog, Vue, Svelte, Dart.

### Phase 6 (remaining) — ecosystem

- `bujigraph_save_result` MCP tool — agent Q&A → graph nodes (closes feedback loop). Half day.
- `bujigraph query "<question>"` standalone CLI w/ token budget (already in MCP, expose as command).
- `bujigraph benchmark` token-reduction harness (graphify parity).
- `bujigraph add <url>` URL ingest with safe_fetch.
- Git hooks installer (post-commit/post-checkout) like graphify.
- BeforeTool plugins for OpenCode, Gemini CLI (still useful even with MCP for tools that don't speak MCP yet).
- Homebrew tap (`TechnoAllianceAE/tap`).
- `npm`/`pip` shim packages that wrap the binary.
- Docs site at `bujigraph.dev`.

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
- **Cross-file resolution (post-P5a)**: import-aware first, same-package preference second, single-match third. Multi-match without disambiguation dropped. Beats graphify's bare-name fallback on every corpus tested.
- **Import map storage**: per-file `Attrs["imports"]` (JS/Py shape: `[{local, remote, source}]`) and `Attrs["go_imports"]` (Go shape: `[{local, path}]`). Queryable from MCP `bujigraph_explain` since Attrs serialise into graph.json.
- **MCP hot-reload**: server watches `graph.json` via fsnotify and atomically swaps the in-memory graph pointer on rebuild. Means `bujigraph watch` updates flow through to running agent sessions without restart.

## Repo

- Code: https://github.com/TechnoAllianceAE/bujigraph
- License: MIT (graphify upstream is also MIT)
- Module: `github.com/TechnoAllianceAE/bujigraph`
- Workspace location: `/Users/afzal/Projects/bujicoder/bujigraph/` (sibling to `bujicoder-enterprise/` and `bujicoder/` OSS CLI)
