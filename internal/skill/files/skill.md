---
name: bujigraph
description: Build a queryable knowledge graph from any folder of code, docs, papers, images, or videos.
---

# bujigraph

Run `bujigraph .` on a folder. Reads files, builds a knowledge graph, writes interactive HTML + queryable JSON + plain-language report.

## When to use

- User asks to "map", "graph", "explore", "explain the structure of", or "make sense of" a codebase or notes folder.
- User wants to understand relationships between files, modules, concepts, or design rationale.
- User wants to find god nodes, hidden dependencies, or surprising connections.

## How to invoke

```bash
bujigraph .                              # current folder
bujigraph /path/to/repo --out ./out      # custom output dir
bujigraph . --no-llm                     # AST-only, no LLM extraction
bujigraph . --lang go,python             # restrict to specific languages
bujigraph update                         # incremental refresh (re-process changed files only)
bujigraph clone https://github.com/owner/repo
bujigraph merge-graphs a/graph.json b/graph.json -o merged.json
```

## Outputs

```
bujigraph-out/
├── graph.html       interactive — open in any browser, click nodes, search
├── graph.json       persistent — query weeks later without re-reading files
├── GRAPH_REPORT.md  god nodes, surprising connections, suggested questions
└── cache/           SHA256 cache split into ast/ and semantic/
```

## Edge tags

Every relationship is tagged: `EXTRACTED` (found directly in source), `INFERRED` (reasonable inference, with confidence score), or `AMBIGUOUS` (flagged for review). You always know what was found vs guessed.

## Ignore patterns

Add `.bujigraphignore` (gitignore syntax) to exclude folders.
