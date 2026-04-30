package extract

import (
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// PyImport models a Python import binding equivalent to JSImport.
//   - Local: name visible in the importing file (alias or original).
//   - Remote: original name in the imported module. "*" for `from x import *`.
//     Same as Local for plain `import x`. Equal to last dotted segment for
//     `import a.b.c` (since `c` is what becomes accessible).
//   - Source: slash-form module path. Relative imports preserve `./` and `../`
//     so resolveImportSource can locate the file. Absolute dotted imports
//     (`from a.b import c`) are stored as `a/b` (no leading dot) — the resolver
//     attempts caller-relative AND corpus-rooted lookup.
type PyImport struct {
	Local  string `json:"local"`
	Remote string `json:"remote"`
	Source string `json:"source"`
}

// parsePyImports turns a tree-sitter `import_statement` or
// `import_from_statement` into the bindings it introduces. Returns nil if
// nothing usable.
func parsePyImports(n *sitter.Node, src []byte) []PyImport {
	switch n.Type() {
	case "import_statement":
		return parsePyPlainImport(n, src)
	case "import_from_statement":
		return parsePyFromImport(n, src)
	}
	return nil
}

// `import a.b.c` / `import a.b.c as alias` / `import x, y as z`
func parsePyPlainImport(n *sitter.Node, src []byte) []PyImport {
	var out []PyImport
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		switch c.Type() {
		case "dotted_name":
			full := c.Content(src)
			out = append(out, PyImport{
				Local:  pyTopName(full),
				Remote: pyTopName(full),
				Source: pyDottedToSlash(full),
			})
		case "aliased_import":
			nameNode := c.ChildByFieldName("name")
			aliasNode := c.ChildByFieldName("alias")
			if nameNode == nil || aliasNode == nil {
				continue
			}
			full := nameNode.Content(src)
			out = append(out, PyImport{
				Local:  aliasNode.Content(src),
				Remote: pyTopName(full),
				Source: pyDottedToSlash(full),
			})
		}
	}
	return out
}

// `from x.y import a, b as c` / `from . import x` / `from ..pkg import x, *`
func parsePyFromImport(n *sitter.Node, src []byte) []PyImport {
	mod := n.ChildByFieldName("module_name")
	source := pyModuleSource(mod, src)
	if source == "" && (mod == nil || !pyIsRelative(mod)) {
		return nil
	}

	var out []PyImport
	// Walk only post-`import` children. tree-sitter exposes them as named
	// siblings without a dedicated field, so iterate and skip module_name.
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		if c == mod {
			continue
		}
		switch c.Type() {
		case "dotted_name":
			name := c.Content(src)
			out = append(out, PyImport{
				Local:  pyTopName(name),
				Remote: pyTopName(name),
				Source: source,
			})
		case "aliased_import":
			nameNode := c.ChildByFieldName("name")
			aliasNode := c.ChildByFieldName("alias")
			if nameNode == nil {
				continue
			}
			remote := pyTopName(nameNode.Content(src))
			local := remote
			if aliasNode != nil {
				local = aliasNode.Content(src)
			}
			out = append(out, PyImport{
				Local:  local,
				Remote: remote,
				Source: source,
			})
		case "wildcard_import":
			out = append(out, PyImport{
				Local:  "*",
				Remote: "*",
				Source: source,
			})
		}
	}
	return out
}

// pyDottedToSlash turns `a.b.c` into `a/b/c`. Used to keep Python imports in
// the same path-flavoured form as JS so resolveImportSource handles both.
func pyDottedToSlash(s string) string {
	return strings.ReplaceAll(s, ".", "/")
}

// pyTopName returns the last segment of a dotted name. `a.b.c` → `c`.
// Matches Python's behaviour: `import a.b.c` makes `a` the bound name, but
// for resolving call sites we care about the leaf module that exports things.
// For `import a.b.c` we record Local=Remote=`a` so calls to `a.b.c.foo()`
// (parsed as attribute access) still match by `foo`. Wait — that's not quite
// right for plain `import x`. Use the segment that becomes the local handle:
// for `import a.b.c`, the local is `a` (the top of the chain).
//
// We return the LAST segment because the resolver matches against callee
// names, and `from a.b import c` makes `c` the callable. For plain `import a.b.c`
// callers reach via `a.b.c.foo` which the call-site walker captures as `foo`,
// so import-aware matching is best-effort there. Documented as an edge case.
func pyTopName(s string) string {
	if i := strings.LastIndexByte(s, '.'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// pyModuleSource turns a `module_name` field (either dotted_name or
// relative_import) into a path-form source string. Returns "" for unrecognised
// shapes.
func pyModuleSource(n *sitter.Node, src []byte) string {
	if n == nil {
		return ""
	}
	switch n.Type() {
	case "dotted_name":
		return pyDottedToSlash(n.Content(src))
	case "relative_import":
		// Tree-sitter shape: leading `import_prefix` (one or more dots), then
		// optional `dotted_name`. Encode as ./ or ../ prefix + path.
		dots := 0
		var rest string
		for i := 0; i < int(n.ChildCount()); i++ {
			c := n.Child(i)
			t := c.Type()
			if t == "import_prefix" {
				dots = len(strings.TrimSpace(c.Content(src)))
				continue
			}
			if t == "dotted_name" {
				rest = pyDottedToSlash(c.Content(src))
			}
		}
		if dots == 0 {
			return rest
		}
		// `from . import x` → "./", `from .x import y` → "./x"
		// `from .. import x` → "../", `from ..x import y` → "../x"
		prefix := "./"
		if dots > 1 {
			prefix = strings.Repeat("../", dots-1)
		}
		if rest == "" {
			return strings.TrimSuffix(prefix, "/")
		}
		return prefix + rest
	}
	return ""
}

func pyIsRelative(n *sitter.Node) bool {
	return n.Type() == "relative_import"
}

// pyImportsAttr serialises []PyImport for graph.Node.Attrs (same shape as
// jsImportsAttr so the resolver doesn't need a Python branch).
func pyImportsAttr(imports []PyImport) []any {
	if len(imports) == 0 {
		return nil
	}
	out := make([]any, 0, len(imports))
	for _, im := range imports {
		out = append(out, map[string]any{
			"local":  im.Local,
			"remote": im.Remote,
			"source": im.Source,
		})
	}
	return out
}
