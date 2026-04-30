package build

import (
	"path"
	"strings"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

// ResolveCrossFile rewrites edges with relation == "unresolved_call" to
// concrete `calls` edges by looking up the callee name in a global symbol
// table built from all node labels.
//
// Resolution precedence (most specific wins):
//  1. Caller's import map identifies a source file that defines the symbol
//     (TS/JS: file Attrs["imports"] populated by parseJSImports).
//  2. Single same-package match (caller and candidate share a directory).
//  3. Single global match across the corpus.
//  4. Otherwise drop. Multi-match without disambiguation is dropped because
//     bare-name resolution on common method names (toString, map, get, …)
//     is wrong more often than right.
//
// Encoding contract: extractors emit edges of the form
//
//	{From: <callerNodeID>, To: "name:<callee>", Relation: "unresolved_call"}
//
// where <callee> is the bare identifier from the call site. Methods may be
// stored with a "Class.method" or just "method" key — the resolver tries
// both.
func ResolveCrossFile(g *graph.Graph) {
	if len(g.Edges) == 0 {
		return
	}

	idx := make(map[string]graph.Node, len(g.Nodes))
	byName := map[string][]string{}
	// fileByPath: source_file -> file node ID (for import target lookup).
	fileByPath := map[string]string{}
	for _, n := range g.Nodes {
		idx[n.ID] = n
		switch n.Type {
		case "function", "method", "class", "interface", "type", "struct":
			byName[n.Label] = append(byName[n.Label], n.ID)
			if dot := strings.LastIndexByte(n.Label, '.'); dot > 0 {
				byName[n.Label[dot+1:]] = append(byName[n.Label[dot+1:]], n.ID)
			}
		case "file":
			if n.SourceFile != "" {
				fileByPath[n.SourceFile] = n.ID
			}
		}
	}

	importMaps := buildImportMaps(g.Nodes, fileByPath)
	goImportMaps := buildGoImportMaps(g.Nodes)

	out := make([]graph.Edge, 0, len(g.Edges))
	seen := make(map[string]bool, len(g.Edges))
	for _, e := range g.Edges {
		key := e.From + "→" + e.To + "::" + e.Relation
		if seen[key] {
			continue
		}
		seen[key] = true
		if e.Relation != "unresolved_call" {
			out = append(out, e)
			continue
		}
		if !strings.HasPrefix(e.To, "name:") {
			continue
		}
		name := strings.TrimPrefix(e.To, "name:")
		caller := idx[e.From]

		// Aliased import: callee uses local alias but defs are stored under
		// remote name. Try the remote-name lookup first when an alias maps.
		matches := byName[name]
		if caller.SourceFile != "" {
			if entries, ok := importMaps[caller.SourceFile]; ok {
				if im, ok := entries[name]; ok && im.remote != "" && im.remote != name && im.remote != "default" && im.remote != "*" {
					if extra := byName[im.remote]; len(extra) > 0 {
						matches = append(matches, extra...)
					}
				}
			}
		}
		if len(matches) == 0 {
			continue
		}

		// Go-specific: resolver narrows by package alias when present.
		var goPkg string
		if e.Attrs != nil {
			if s, ok := e.Attrs["go_pkg"].(string); ok {
				goPkg = s
			}
		}
		to, kind := pickMatch(matches, idx, caller, name, importMaps, goPkg, goImportMaps)
		if to == "" || to == e.From {
			continue
		}
		ck := e.From + "→" + to + "::calls"
		if seen[ck] {
			continue
		}
		seen[ck] = true
		out = append(out, graph.Edge{
			From: e.From, To: to, Relation: "calls", Kind: kind,
		})
	}
	g.Edges = out
}

// nameImport captures one resolved import binding for a single file.
// remote/source preserved so the resolver can match by either the local
// alias (`baz` in `import { bar as baz }`) or the remote name (`bar`).
type nameImport struct {
	remote     string
	sourcePath string // raw specifier; resolver normalises against fileByPath
	targetFile string // resolved source_file path, "" if unresolved
}

// importMap[fileSourcePath][localName] = nameImport entry.
type importMap map[string]map[string]nameImport

// goImportMap[fileSourcePath][packageAlias] = full import path.
// Keeps Go separate from JS/Py because Go imports don't bind individual
// symbols — calls reach through the package name (`pkg.Func()`).
type goImportMap map[string]map[string]string

// buildGoImportMaps reads file-node Attrs["go_imports"] populated by the Go
// extractor. Skips files without imports.
func buildGoImportMaps(nodes []graph.Node) goImportMap {
	out := goImportMap{}
	for _, n := range nodes {
		if n.Type != "file" || n.SourceFile == "" || n.Attrs == nil {
			continue
		}
		raw, ok := n.Attrs["go_imports"]
		if !ok {
			continue
		}
		list, ok := raw.([]any)
		if !ok {
			continue
		}
		entries := map[string]string{}
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			local, _ := m["local"].(string)
			path, _ := m["path"].(string)
			if local == "" || path == "" {
				continue
			}
			entries[local] = path
		}
		if len(entries) > 0 {
			out[n.SourceFile] = entries
		}
	}
	return out
}

// pathDirSafe returns the directory of p without panicking on empty input.
func pathDirSafe(p string) string {
	if p == "" {
		return ""
	}
	return path.Dir(p)
}

// buildImportMaps reads file-node Attrs["imports"] (populated by
// parseJSImports) and resolves each import's source specifier to a concrete
// source_file path using fileByPath as the corpus index.
func buildImportMaps(nodes []graph.Node, fileByPath map[string]string) importMap {
	out := importMap{}
	for _, n := range nodes {
		if n.Type != "file" || n.SourceFile == "" || n.Attrs == nil {
			continue
		}
		raw, ok := n.Attrs["imports"]
		if !ok {
			continue
		}
		list, ok := raw.([]any)
		if !ok {
			continue
		}
		entries := map[string]nameImport{}
		for _, item := range list {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			local, _ := m["local"].(string)
			remote, _ := m["remote"].(string)
			source, _ := m["source"].(string)
			if local == "" || source == "" {
				continue
			}
			entries[local] = nameImport{
				remote:     remote,
				sourcePath: source,
				targetFile: resolveImportSource(n.SourceFile, source, fileByPath),
			}
		}
		if len(entries) > 0 {
			out[n.SourceFile] = entries
		}
	}
	return out
}

// resolveImportSource turns a specifier like "./util" or "a/b/c" (the latter
// from `from a.b.c import x` after dotted→slash conversion) into a concrete
// source_file path present in fileByPath. Returns "" for unresolved or for
// bare external module specifiers ("react", "os"). Tries TS/JS extensions
// for relative specifiers and Python extensions plus dotted-path resolution
// for the rest.
func resolveImportSource(callerFile, specifier string, fileByPath map[string]string) string {
	relative := strings.HasPrefix(specifier, ".")
	base := ""
	if relative {
		base = path.Dir(callerFile)
	}
	target := path.Clean(path.Join(base, specifier))

	candidates := pathCandidates(target)
	for _, c := range candidates {
		if _, ok := fileByPath[c]; ok {
			return c
		}
	}

	// Absolute Python-style imports (`from a.b.c import x` → "a/b/c") may
	// resolve from any package root in the corpus. Suffix-match fileByPath
	// keys for `<specifier>.py` or `<specifier>/__init__.py`.
	if !relative && specifier != "" {
		for _, suffix := range []string{".py", "/__init__.py"} {
			needle := specifier + suffix
			for fp := range fileByPath {
				if fp == needle || strings.HasSuffix(fp, "/"+needle) {
					return fp
				}
			}
		}
	}
	return ""
}

// pathCandidates expands a base path into per-language extension/index variants.
// Order matters — most specific first so the loop short-circuits on the
// likeliest match.
func pathCandidates(target string) []string {
	return []string{
		target,
		// TS/JS
		target + ".ts",
		target + ".tsx",
		target + ".js",
		target + ".jsx",
		target + ".mjs",
		target + ".cjs",
		path.Join(target, "index.ts"),
		path.Join(target, "index.tsx"),
		path.Join(target, "index.js"),
		path.Join(target, "index.jsx"),
		// Python
		target + ".py",
		path.Join(target, "__init__.py"),
	}
}

// pickMatch chooses among candidate node IDs given the caller's location and
// import map. Returns the chosen ID and the edge kind. Empty ID means no
// confident pick — caller drops the edge.
func pickMatch(candidates []string, idx map[string]graph.Node, caller graph.Node, name string, imports importMap, goPkg string, goImports goImportMap) (string, graph.EdgeKind) {
	// 1a) Go-specific: caller calls `pkg.Func()`, `pkg` is in caller's import
	// map. Restrict to nodes whose source_file is in a directory matching the
	// import path's tail.
	if goPkg != "" && caller.SourceFile != "" {
		if entries, ok := goImports[caller.SourceFile]; ok {
			if path, ok := entries[goPkg]; ok {
				tail := path
				if i := strings.LastIndexByte(path, '/'); i >= 0 {
					tail = path[i+1:]
				}
				for _, id := range candidates {
					n := idx[id]
					dir := pathDirSafe(n.SourceFile)
					if dir == "" {
						continue
					}
					if endsWith(dir, "/"+tail) || dir == tail {
						return id, graph.Extracted
					}
				}
				// Import known but symbol absent from imported package — drop.
				return "", graph.Inferred
			}
		}
	}

	// 1b) JS/Py import-aware match: caller's file imports `name` from a known source.
	if caller.SourceFile != "" {
		if entries, ok := imports[caller.SourceFile]; ok {
			if im, ok := entries[name]; ok && im.targetFile != "" {
				// Prefer candidates whose source_file is the imported one.
				// Match by remote name when present (handles `bar as baz` aliasing).
				probe := name
				if im.remote != "" && im.remote != "default" && im.remote != "*" {
					probe = im.remote
				}
				for _, id := range candidates {
					n := idx[id]
					if n.SourceFile != im.targetFile {
						continue
					}
					if n.Label == probe || endsWith(n.Label, "."+probe) {
						return id, graph.Extracted
					}
				}
				// Source matched but symbol not found there → distrust other candidates.
				return "", graph.Inferred
			}
		}
	}

	// 2) Single global match.
	if len(candidates) == 1 {
		return candidates[0], graph.Inferred
	}

	// 3) Same-package preference for multi-match.
	if caller.SourceFile != "" {
		callerDir := path.Dir(caller.SourceFile)
		var samePkg []string
		for _, id := range candidates {
			if path.Dir(idx[id].SourceFile) == callerDir {
				samePkg = append(samePkg, id)
			}
		}
		if len(samePkg) == 1 {
			return samePkg[0], graph.Inferred
		}
	}
	return "", graph.Inferred
}

func endsWith(s, suffix string) bool {
	return len(s) >= len(suffix) && s[len(s)-len(suffix):] == suffix
}
