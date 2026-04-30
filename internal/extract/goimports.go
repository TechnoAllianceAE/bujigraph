package extract

import (
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
)

// GoImport models one Go import binding.
//   - Local: the package alias visible in source. Defaults to the last segment
//     of the import path; explicit alias when `import x "y/z"` is used. "."
//     for dot-imports, "_" for blank imports — both stored but flagged so the
//     resolver knows to skip identifier scoping.
//   - Path: the full import path ("github.com/foo/bar/pkg" or "fmt").
type GoImport struct {
	Local string `json:"local"`
	Path  string `json:"path"`
}

// parseGoImports walks an `import_spec` tree-sitter node (a single import line)
// and returns the binding it introduces, or zero-value if unparseable.
func parseGoImports(spec *sitter.Node, src []byte) GoImport {
	path := goImportSpecPath(spec, src)
	if path == "" {
		return GoImport{}
	}
	alias := goImportSpecAlias(spec, src)
	if alias == "" {
		alias = goPathLastSegment(path)
	}
	return GoImport{Local: alias, Path: path}
}

func goImportSpecPath(spec *sitter.Node, src []byte) string {
	for i := 0; i < int(spec.NamedChildCount()); i++ {
		c := spec.NamedChild(i)
		if c.Type() == "interpreted_string_literal" || c.Type() == "raw_string_literal" {
			return strings.Trim(c.Content(src), "\"`")
		}
	}
	return ""
}

func goImportSpecAlias(spec *sitter.Node, src []byte) string {
	// Tree-sitter exposes alias as a child of type "package_identifier",
	// "blank_identifier", or "dot" appearing before the path string.
	for i := 0; i < int(spec.ChildCount()); i++ {
		c := spec.Child(i)
		switch c.Type() {
		case "package_identifier":
			return c.Content(src)
		case "blank_identifier":
			return "_"
		case "dot":
			return "."
		}
	}
	return ""
}

func goPathLastSegment(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[i+1:]
	}
	return path
}

// goImportsAttr serialises []GoImport for graph.Node.Attrs. Shape diverges
// from JS/Py: Go uses a `path` field instead of `remote`/`source`. Resolver
// reads attrs["go_imports"] (separate key) so the JS/Py path stays clean.
func goImportsAttr(imports []GoImport) []any {
	if len(imports) == 0 {
		return nil
	}
	out := make([]any, 0, len(imports))
	for _, im := range imports {
		out = append(out, map[string]any{
			"local": im.Local,
			"path":  im.Path,
		})
	}
	return out
}
