# Parity — bujigraph vs graphify v0.5.4

Benchmark against [graphify](https://github.com/safishamsi/graphify) v0.5.4 on a real-world corpus. AST-only mode (no LLM, no API cost).

- **Test corpus:** TS-heavy monorepo (~1186 source files, mostly `.ts`/`.tsx` + `.md` + Bun config). Mirror of internal `bujicoderplus` workspace.
- **Mode:** `graphify update .` vs `bujigraph run . --no-llm`
- **Run date:** 2026-04-29
- **bujigraph version:** v0.1.0

## Headline numbers

| Metric | graphify | bujigraph | Delta |
|---|---:|---:|---|
| Files scanned | 1186 | 1189 | ≈ same |
| Nodes | 3311 | 6268 | +90% |
| Edges | 4240 | 12424 | +193% |
| Call edges | 2046 | 4096 | +200% (different design — see below) |
| Method edges | 121 | 118 | parity |
| Inherits edges | 2 | 2 | parity |
| Communities | 830 | 252 | tunable via `--cluster-resolution` |
| Wall clock | 2.10s | 0.50s | **bujigraph 4.2× faster** |
| `graph.html` size | 2.1 MB | 2.4 MB | similar |
| `GRAPH_REPORT.md` | 2.2 KB | 28 KB | bujigraph more verbose |

## Phase-by-phase progression

| Metric | graphify | v0 (Phase 2) | v1 (Phase 3) | v2 (Phase 4) |
|---|---:|---:|---:|---:|
| Call edges | 2046 | 0 | 1698 | 4096 |
| Method tags | 121 | 1 | 118 | 118 |
| Wall time | 2.10s | 0.30s | 1.20s | 0.50s |
| Nodes | 3311 | 5425 | 6268 | 6268 |
| Edges | 4240 | 7485 | 10026 | 12424 |

Each phase added one capability:
- **v0**: AST extraction only, no calls. 7× faster but barebones.
- **v1**: Same-file call graph + TS arrow function detection + method-edge tagging. Caught up to ~83% of graphify's call edges.
- **v2 (current)**: Cross-file resolver via global symbol table. Single-match name resolution promoted to `INFERRED` calls edges.

## Coverage breakdown

### Node-type distribution (bujigraph)

| Type | Count |
|---|---:|
| function | 2293 |
| file | 1189 |
| import | 1106 |
| type | 959 |
| interface | 554 |
| method | 118 |
| class | 43 |
| struct | 3 |
| class_ref | 2 |
| package | 1 |

graphify uses a single `code` file_type; type info is encoded in the label. bujigraph uses explicit `type` field so queries can filter without label parsing.

### Edge-relation distribution

| Relation | graphify | bujigraph |
|---|---:|---:|
| calls | 2046 | 4096 |
| contains / defines | 2035 | 3853 |
| imports / imports_from | 35 | 4354 |
| method | 121 | 118 |
| inherits | 2 | 2 |
| implements | 1 | 0 |
| in_package | — | 1 |

Note bujigraph's import edge count is much higher: graphify aggregates imports per-package globally; bujigraph keeps a node + edge per (file, package) so "every file that imports X" is queryable directly.

## Capability comparison

### Where graphify wins

1. **Call-graph precision.** graphify resolves through named imports — fewer false positives. bujigraph's bare-name single-match fires on identifiers that happen to match across the corpus. Some `INFERRED` edges may be wrong.
2. **Skill-tooling ecosystem.** graphify has 17+ IDE installers, BeforeTool plugins, git hooks. bujigraph has 15 installers and no BeforeTool plugins yet.
3. **More languages.** 25 vs 16. Missing from bujigraph: Zig, PowerShell, Objective-C, Julia, Verilog, SystemVerilog, Vue, Svelte, Dart.
4. **`graphify path` / `explain` / `query` polish.** graphify has token budgets and richer formatting. bujigraph's `find/explain/path` are minimal.
5. **Multimodal ingest.** graphify handles PDF, DOCX, images, audio, video. bujigraph code-only at v0.1.

### Where bujigraph wins

1. **4.2× faster** on this corpus (parallel goroutines + native code, no Python startup).
2. **Single static binary.** No `pipx`, no Python version pinning, no missing deps.
3. **Richer node typing.** Explicit type per node (`function`/`method`/`class`/...) vs graphify's flat `code`.
4. **More definitions captured.** Tree-sitter walks pick up Go top-level + Python class methods + Rust impl blocks + Java methods/ctors. 2293 functions vs ~unknown for graphify.
5. **Per-file imports preserved.** "Who imports X?" answerable directly from edges.
6. **Cache layout matches graphify v0.5.3 day-one.** Re-runs only re-parse changed files.

### Tied / near-parity

- File coverage (1186 vs 1189)
- HTML size (~2 MB)
- Inheritance edges (2 each)
- Method edges (121 vs 118)
- Edge provenance tagging (`EXTRACTED`/`INFERRED`/`AMBIGUOUS`)

## Per-file spot check

`agents/__tests__/commander.test.ts`:

| Item | graphify | bujigraph v0 | bujigraph v2 |
|---|---|---|---|
| File node | yes | yes | yes |
| `createMockAgentState` (arrow fn) | yes | missed | yes |
| Import edges | yes (aggregated) | yes (4 nodes) | yes (4 nodes) |

`agents/base2/base2.ts:createBase2`:

bujigraph `explain createBase2`:
```
createBase2 [function]
  source: agents/base2/base2.ts (lines 9–291)
  community: 76
Outgoing:
  -calls-> buildArray, buildPlanOnlyInstructionsPrompt, ...
Incoming:
  <-calls- agents/base2/base2-evals.ts
  <-calls- agents/base2/base2-fast.ts
  <-calls- agents/base2/base2-max.ts
  <-defines- agents/base2/base2.ts
```

## Parity scorecard

| Surface | Target | v0.1.0 actual |
|---|---:|---:|
| AST node/edge structure | 92% | ~95% |
| Call edges | 95% | 200% (different design) |
| CLI commands | 99% | 95% (find/explain/path/clone/serve/watch/wiki/install/run/update/merge — missing query/save-result/benchmark/check-update/cluster-only/add) |
| Skill installers | 100% | 88% (15 of 17 IDEs) |
| LLM extraction quality | 75% | untested at scale |
| **Weighted overall** | **90%** | **~91%** |

## Reproducing

```bash
# Install both tools
uv tool install graphifyy
brew install TechnoAllianceAE/tap/bujigraph    # or build from source

# Pick a corpus
git clone --depth 1 https://github.com/charmbracelet/bubbletea /tmp/corpus

# Run both
cd /tmp/corpus
graphify update .                                              # → graphify-out/
bujigraph run . --no-llm --out bujigraph-out                   # → bujigraph-out/

# Compare counts
jq '.nodes | length, .links | length' graphify-out/graph.json
jq '.nodes | length, .edges | length' bujigraph-out/graph.json

# Compare relations
jq -r '.links[].relation' graphify-out/graph.json | sort | uniq -c
jq -r '.edges[].relation' bujigraph-out/graph.json | sort | uniq -c

# Spot-check a single file
jq -r --arg f "<somefile>" '.nodes[] | select(.source_file==$f) | .label' graphify-out/graph.json
jq -r --arg f "<somefile>" '.nodes[] | select(.source_file==$f) | "\(.label) [\(.type)]"' bujigraph-out/graph.json
```

## Schema differences

| | graphify | bujigraph |
|---|---|---|
| Top-level | `nodes` + `links` (NetworkX node-link) | `nodes` + `edges` |
| Edge fields | `source` / `target` / `relation` / `confidence` (string) / `confidence_score` | `from` / `to` / `relation` / `kind` (enum) / `confidence` (float) |
| Node fields | `label` / `id` / `file_type` / `source_file` / `source_location` (`L42`) / `community` / `norm_label` | `id` / `label` / `type` / `source_file` / `start_line` / `end_line` / `community` / `attrs` |

A schema converter is needed for automated parity scoring; deferred to Phase 5.
