package extract

import (
	sitter "github.com/smacker/go-tree-sitter"
)

// JSImport describes a single import binding for TS/JS.
//   - Local: the identifier visible in the importing file.
//   - Remote: the original name in the imported file. Equal to Local for
//     non-aliased named imports. "default" for default imports. "*" for
//     namespace imports (`import * as ns from "./x"`).
//   - Source: the raw import specifier ("./util", "react", "@scope/pkg", …).
//     Path resolution (extension/index suffixing) happens at resolve time.
type JSImport struct {
	Local  string `json:"local"`
	Remote string `json:"remote"`
	Source string `json:"source"`
}

// parseJSImports walks an `import_statement` tree-sitter node and returns one
// JSImport per visible binding. Returns nil for side-effect imports
// (`import "./style.css"`) since they introduce no local names.
func parseJSImports(n *sitter.Node, src []byte) []JSImport {
	source := jsImportSource(n, src)
	if source == "" {
		return nil
	}
	var clause *sitter.Node
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		if c.Type() == "import_clause" {
			clause = c
			break
		}
	}
	if clause == nil {
		return nil
	}
	var out []JSImport
	for i := 0; i < int(clause.NamedChildCount()); i++ {
		c := clause.NamedChild(i)
		switch c.Type() {
		case "identifier":
			// Default import: `import Foo from "./x"`
			out = append(out, JSImport{Local: c.Content(src), Remote: "default", Source: source})
		case "namespace_import":
			// `import * as ns from "./x"`
			for j := 0; j < int(c.NamedChildCount()); j++ {
				gc := c.NamedChild(j)
				if gc.Type() == "identifier" {
					out = append(out, JSImport{Local: gc.Content(src), Remote: "*", Source: source})
					break
				}
			}
		case "named_imports":
			// `import { foo, bar as baz } from "./x"`
			for j := 0; j < int(c.NamedChildCount()); j++ {
				spec := c.NamedChild(j)
				if spec.Type() != "import_specifier" {
					continue
				}
				name := childText(spec, "name", src)
				alias := childText(spec, "alias", src)
				if name == "" {
					continue
				}
				local := alias
				if local == "" {
					local = name
				}
				out = append(out, JSImport{Local: local, Remote: name, Source: source})
			}
		}
	}
	return out
}

// jsImportsAttr converts []JSImport into a serialisable form for Node.Attrs.
// Stored as []map[string]any since graph.Node.Attrs uses generic JSON shapes.
func jsImportsAttr(imports []JSImport) []any {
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

