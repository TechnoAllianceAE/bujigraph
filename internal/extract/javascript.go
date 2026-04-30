package extract

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	tsjs "github.com/smacker/go-tree-sitter/javascript"
	tstsx "github.com/smacker/go-tree-sitter/typescript/tsx"
	tsts "github.com/smacker/go-tree-sitter/typescript/typescript"

	"github.com/TechnoAllianceAE/bujigraph/internal/ingest"
	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

func init() {
	Register(&jsTsExtractor{lang: "javascript", grammar: tsjs.GetLanguage()})
	Register(&jsTsExtractor{lang: "typescript", grammar: tsts.GetLanguage(), tsxFallback: tstsx.GetLanguage()})
}

type jsTsExtractor struct {
	lang        string
	grammar     *sitter.Language
	tsxFallback *sitter.Language
}

func (j *jsTsExtractor) Lang() string { return j.lang }

func (j *jsTsExtractor) Extract(f ingest.File, src []byte) ([]graph.Node, []graph.Edge, error) {
	parser := sitter.NewParser()
	g := j.grammar
	if j.tsxFallback != nil && strings.HasSuffix(f.RelPath, ".tsx") {
		g = j.tsxFallback
	}
	parser.SetLanguage(g)
	tree, err := parser.ParseCtx(context.Background(), nil, src)
	if err != nil {
		return nil, nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	fileID := nodeID("file", f.RelPath, "")
	fileAttrs := map[string]any{"lang": j.lang}
	nodes := []graph.Node{{
		ID:         fileID,
		Label:      f.RelPath,
		Type:       "file",
		SourceFile: f.RelPath,
		Attrs:      fileAttrs,
	}}
	var edges []graph.Edge
	var fileImports []JSImport

	// defs: name → node id, for same-file call resolution.
	defs := map[string]string{}

	addDef := func(name, id string) {
		if name != "" && defs[name] == "" {
			defs[name] = id
		}
	}

	walk(root, src, func(n *sitter.Node) {
		switch n.Type() {
		case "function_declaration", "generator_function_declaration":
			name := childText(n, "name", src)
			if name == "" {
				return
			}
			id := nodeID("function", f.RelPath, name)
			nodes = append(nodes, graph.Node{
				ID: id, Label: name, Type: "function",
				SourceFile: f.RelPath,
				StartLine:  int(n.StartPoint().Row) + 1,
				EndLine:    int(n.EndPoint().Row) + 1,
			})
			edges = append(edges, graph.Edge{From: fileID, To: id, Relation: "defines", Kind: graph.Extracted})
			addDef(name, id)

		case "lexical_declaration", "variable_declaration":
			for i := 0; i < int(n.NamedChildCount()); i++ {
				vd := n.NamedChild(i)
				if vd.Type() != "variable_declarator" {
					continue
				}
				name := childText(vd, "name", src)
				if name == "" {
					continue
				}
				val := vd.ChildByFieldName("value")
				if val == nil {
					continue
				}
				vt := val.Type()
				if vt != "arrow_function" && vt != "function_expression" && vt != "function" {
					continue
				}
				id := nodeID("function", f.RelPath, name)
				nodes = append(nodes, graph.Node{
					ID: id, Label: name, Type: "function",
					SourceFile: f.RelPath,
					StartLine:  int(vd.StartPoint().Row) + 1,
					EndLine:    int(vd.EndPoint().Row) + 1,
					Attrs:      map[string]any{"kind": "arrow"},
				})
				edges = append(edges, graph.Edge{From: fileID, To: id, Relation: "defines", Kind: graph.Extracted})
				addDef(name, id)
			}

		case "class_declaration":
			name := childText(n, "name", src)
			if name == "" {
				return
			}
			id := nodeID("class", f.RelPath, name)
			nodes = append(nodes, graph.Node{
				ID: id, Label: name, Type: "class",
				SourceFile: f.RelPath,
				StartLine:  int(n.StartPoint().Row) + 1,
				EndLine:    int(n.EndPoint().Row) + 1,
			})
			edges = append(edges, graph.Edge{From: fileID, To: id, Relation: "defines", Kind: graph.Extracted})
			addDef(name, id)

			body := n.ChildByFieldName("body")
			if body != nil {
				for i := 0; i < int(body.NamedChildCount()); i++ {
					m := body.NamedChild(i)
					if m.Type() != "method_definition" {
						continue
					}
					mname := childText(m, "name", src)
					if mname == "" {
						continue
					}
					mid := nodeID("method", f.RelPath, name+"."+mname)
					nodes = append(nodes, graph.Node{
						ID: mid, Label: name + "." + mname, Type: "method",
						SourceFile: f.RelPath,
						StartLine:  int(m.StartPoint().Row) + 1,
						EndLine:    int(m.EndPoint().Row) + 1,
					})
					edges = append(edges, graph.Edge{From: id, To: mid, Relation: "method", Kind: graph.Extracted})
					addDef(mname, mid)
				}
			}

		case "interface_declaration":
			name := childText(n, "name", src)
			if name == "" {
				return
			}
			id := nodeID("interface", f.RelPath, name)
			nodes = append(nodes, graph.Node{
				ID: id, Label: name, Type: "interface",
				SourceFile: f.RelPath,
				StartLine:  int(n.StartPoint().Row) + 1,
				EndLine:    int(n.EndPoint().Row) + 1,
			})
			edges = append(edges, graph.Edge{From: fileID, To: id, Relation: "defines", Kind: graph.Extracted})
			addDef(name, id)

		case "type_alias_declaration":
			name := childText(n, "name", src)
			if name == "" {
				return
			}
			id := nodeID("type", f.RelPath, name)
			nodes = append(nodes, graph.Node{
				ID: id, Label: name, Type: "type",
				SourceFile: f.RelPath,
				StartLine:  int(n.StartPoint().Row) + 1,
				EndLine:    int(n.EndPoint().Row) + 1,
			})
			edges = append(edges, graph.Edge{From: fileID, To: id, Relation: "defines", Kind: graph.Extracted})
			addDef(name, id)

		case "import_statement":
			impSrc := jsImportSource(n, src)
			if impSrc == "" {
				return
			}
			id := nodeID("import", "", impSrc)
			nodes = append(nodes, graph.Node{ID: id, Label: impSrc, Type: "import"})
			edges = append(edges, graph.Edge{From: fileID, To: id, Relation: "imports", Kind: graph.Extracted})
			fileImports = append(fileImports, parseJSImports(n, src)...)
		}
	})

	if len(fileImports) > 0 {
		fileAttrs["imports"] = jsImportsAttr(fileImports)
	}

	// Second pass: call edges. Resolve callee against same-file defs.
	walk(root, src, func(n *sitter.Node) {
		if n.Type() != "call_expression" {
			return
		}
		fn := n.ChildByFieldName("function")
		if fn == nil {
			return
		}
		var callee string
		switch fn.Type() {
		case "identifier":
			callee = fn.Content(src)
		case "member_expression":
			prop := fn.ChildByFieldName("property")
			if prop != nil {
				callee = prop.Content(src)
			}
		default:
			return
		}
		fromID := enclosingDefID(n, src, f, defs)
		if fromID == "" {
			fromID = fileID
		}
		if toID, ok := defs[callee]; ok {
			if fromID == toID {
				return
			}
			edges = append(edges, graph.Edge{
				From: fromID, To: toID, Relation: "calls", Kind: graph.Extracted,
			})
			return
		}
		edges = append(edges, graph.Edge{
			From: fromID, To: "name:" + callee, Relation: "unresolved_call",
		})
	})

	return nodes, edges, nil
}

// enclosingDefID walks up from a call site to find the nearest function/method/
// class declaration whose id is in defs, returning that id.
func enclosingDefID(n *sitter.Node, src []byte, f ingest.File, defs map[string]string) string {
	for cur := n.Parent(); cur != nil; cur = cur.Parent() {
		switch cur.Type() {
		case "function_declaration", "generator_function_declaration":
			if name := childText(cur, "name", src); name != "" {
				if id, ok := defs[name]; ok {
					return id
				}
			}
		case "method_definition":
			class := nearestClass(cur, src)
			if name := childText(cur, "name", src); name != "" && class != "" {
				if id, ok := defs[class+"."+name]; ok {
					return id
				}
				if id, ok := defs[name]; ok {
					return id
				}
			}
		case "variable_declarator":
			if name := childText(cur, "name", src); name != "" {
				if id, ok := defs[name]; ok {
					return id
				}
			}
		}
	}
	return ""
}

func nearestClass(n *sitter.Node, src []byte) string {
	for cur := n.Parent(); cur != nil; cur = cur.Parent() {
		if cur.Type() == "class_declaration" {
			return childText(cur, "name", src)
		}
	}
	return ""
}

func jsImportSource(n *sitter.Node, src []byte) string {
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		if c.Type() == "string" {
			return strings.Trim(c.Content(src), "\"'`")
		}
	}
	return ""
}
