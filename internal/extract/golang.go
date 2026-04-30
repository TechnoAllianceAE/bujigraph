package extract

import (
	"context"
	"fmt"
	"strings"

	tsgo "github.com/smacker/go-tree-sitter/golang"
	sitter "github.com/smacker/go-tree-sitter"

	"github.com/TechnoAllianceAE/bujigraph/internal/ingest"
	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

func init() { Register(&goExtractor{}) }

type goExtractor struct{}

func (g *goExtractor) Lang() string { return "go" }

func (g *goExtractor) Extract(f ingest.File, src []byte) ([]graph.Node, []graph.Edge, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(tsgo.GetLanguage())
	tree, err := parser.ParseCtx(context.Background(), nil, src)
	if err != nil {
		return nil, nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	pkg := findPackage(root, src)

	fileID := nodeID("file", f.RelPath, "")
	fileAttrs := map[string]any{"lang": "go", "package": pkg}
	nodes := []graph.Node{{
		ID:         fileID,
		Label:      f.RelPath,
		Type:       "file",
		SourceFile: f.RelPath,
		Attrs:      fileAttrs,
	}}
	var edges []graph.Edge
	var fileImports []GoImport

	defs := map[string]string{}
	addDef := func(name, id string) {
		if name != "" && defs[name] == "" {
			defs[name] = id
		}
	}

	pkgID := ""
	if pkg != "" {
		pkgID = nodeID("package", pkg, "")
		nodes = append(nodes, graph.Node{
			ID:    pkgID,
			Label: pkg,
			Type:  "package",
		})
		edges = append(edges, graph.Edge{
			From:     fileID,
			To:       pkgID,
			Relation: "in_package",
			Kind:     graph.Extracted,
		})
	}

	walk(root, src, func(n *sitter.Node) {
		switch n.Type() {
		case "function_declaration":
			name := childText(n, "name", src)
			if name == "" {
				return
			}
			id := nodeID("func", f.RelPath, name)
			nodes = append(nodes, graph.Node{
				ID:         id,
				Label:      name,
				Type:       "function",
				SourceFile: f.RelPath,
				StartLine:  int(n.StartPoint().Row) + 1,
				EndLine:    int(n.EndPoint().Row) + 1,
				Attrs:      map[string]any{"signature": signature(n, src)},
			})
			edges = append(edges, graph.Edge{
				From:     fileID,
				To:       id,
				Relation: "defines",
				Kind:     graph.Extracted,
			})
			addDef(name, id)
		case "method_declaration":
			name := childText(n, "name", src)
			recv := receiverType(n, src)
			if name == "" {
				return
			}
			id := nodeID("method", f.RelPath, recv+"."+name)
			label := name
			if recv != "" {
				label = recv + "." + name
			}
			nodes = append(nodes, graph.Node{
				ID:         id,
				Label:      label,
				Type:       "method",
				SourceFile: f.RelPath,
				StartLine:  int(n.StartPoint().Row) + 1,
				EndLine:    int(n.EndPoint().Row) + 1,
				Attrs:      map[string]any{"receiver": recv, "signature": signature(n, src)},
			})
			edges = append(edges, graph.Edge{
				From:     fileID,
				To:       id,
				Relation: "defines",
				Kind:     graph.Extracted,
			})
			if recv != "" {
				typeID := nodeID("type", f.RelPath, recv)
				edges = append(edges, graph.Edge{
					From:     typeID,
					To:       id,
					Relation: "method",
					Kind:     graph.Extracted,
				})
			}
			addDef(name, id)
			if recv != "" {
				addDef(recv+"."+name, id)
			}
		case "type_declaration":
			for i := 0; i < int(n.NamedChildCount()); i++ {
				spec := n.NamedChild(i)
				if spec.Type() != "type_spec" {
					continue
				}
				name := childText(spec, "name", src)
				if name == "" {
					continue
				}
				kind := "type"
				if spec.NamedChildCount() > 1 {
					switch spec.NamedChild(1).Type() {
					case "struct_type":
						kind = "struct"
					case "interface_type":
						kind = "interface"
					}
				}
				id := nodeID("type", f.RelPath, name)
				nodes = append(nodes, graph.Node{
					ID:         id,
					Label:      name,
					Type:       kind,
					SourceFile: f.RelPath,
					StartLine:  int(spec.StartPoint().Row) + 1,
					EndLine:    int(spec.EndPoint().Row) + 1,
				})
				edges = append(edges, graph.Edge{
					From:     fileID,
					To:       id,
					Relation: "defines",
					Kind:     graph.Extracted,
				})
				addDef(name, id)
			}
		case "import_spec":
			path := importPath(n, src)
			if path == "" {
				return
			}
			id := nodeID("import", "", path)
			nodes = append(nodes, graph.Node{
				ID:    id,
				Label: path,
				Type:  "import",
			})
			edges = append(edges, graph.Edge{
				From:     fileID,
				To:       id,
				Relation: "imports",
				Kind:     graph.Extracted,
			})
			if im := parseGoImports(n, src); im.Path != "" && im.Local != "_" && im.Local != "." {
				fileImports = append(fileImports, im)
			}
		}
	})

	if len(fileImports) > 0 {
		fileAttrs["go_imports"] = goImportsAttr(fileImports)
	}

	walk(root, src, func(n *sitter.Node) {
		if n.Type() != "call_expression" {
			return
		}
		fn := n.ChildByFieldName("function")
		if fn == nil {
			return
		}
		var callee, operand string
		switch fn.Type() {
		case "identifier":
			callee = fn.Content(src)
		case "selector_expression":
			fld := fn.ChildByFieldName("field")
			if fld != nil {
				callee = fld.Content(src)
			}
			if op := fn.ChildByFieldName("operand"); op != nil && op.Type() == "identifier" {
				operand = op.Content(src)
			}
		default:
			return
		}
		fromID := goEnclosingDef(n, src, defs)
		if fromID == "" {
			fromID = fileID
		}
		if toID, ok := defs[callee]; ok && operand == "" {
			if fromID == toID {
				return
			}
			edges = append(edges, graph.Edge{
				From: fromID, To: toID, Relation: "calls", Kind: graph.Extracted,
			})
			return
		}
		edge := graph.Edge{
			From: fromID, To: "name:" + callee, Relation: "unresolved_call",
		}
		if operand != "" {
			edge.Attrs = map[string]any{"go_pkg": operand}
		}
		edges = append(edges, edge)
	})

	return nodes, edges, nil
}

func goEnclosingDef(n *sitter.Node, src []byte, defs map[string]string) string {
	for cur := n.Parent(); cur != nil; cur = cur.Parent() {
		switch cur.Type() {
		case "function_declaration":
			if name := childText(cur, "name", src); name != "" {
				if id, ok := defs[name]; ok {
					return id
				}
			}
		case "method_declaration":
			name := childText(cur, "name", src)
			if name == "" {
				continue
			}
			if id, ok := defs[name]; ok {
				return id
			}
		}
	}
	return ""
}

func findPackage(root *sitter.Node, src []byte) string {
	for i := 0; i < int(root.NamedChildCount()); i++ {
		c := root.NamedChild(i)
		if c.Type() == "package_clause" {
			for j := 0; j < int(c.NamedChildCount()); j++ {
				cc := c.NamedChild(j)
				if cc.Type() == "package_identifier" {
					return cc.Content(src)
				}
			}
		}
	}
	return ""
}

func childText(n *sitter.Node, field string, src []byte) string {
	c := n.ChildByFieldName(field)
	if c == nil {
		return ""
	}
	return c.Content(src)
}

func signature(n *sitter.Node, src []byte) string {
	body := n.ChildByFieldName("body")
	if body == nil {
		return strings.TrimSpace(n.Content(src))
	}
	end := body.StartByte()
	return strings.TrimSpace(string(src[n.StartByte():end]))
}

func receiverType(n *sitter.Node, src []byte) string {
	recv := n.ChildByFieldName("receiver")
	if recv == nil {
		return ""
	}
	for i := 0; i < int(recv.NamedChildCount()); i++ {
		p := recv.NamedChild(i)
		if p.Type() == "parameter_declaration" {
			t := p.ChildByFieldName("type")
			if t != nil {
				s := t.Content(src)
				return strings.TrimPrefix(strings.TrimSpace(s), "*")
			}
		}
	}
	return ""
}

func importPath(n *sitter.Node, src []byte) string {
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		if c.Type() == "interpreted_string_literal" || c.Type() == "raw_string_literal" {
			s := c.Content(src)
			s = strings.Trim(s, "\"`")
			return s
		}
	}
	return ""
}

func walk(n *sitter.Node, src []byte, fn func(*sitter.Node)) {
	fn(n)
	for i := 0; i < int(n.NamedChildCount()); i++ {
		walk(n.NamedChild(i), src, fn)
	}
}

func nodeID(kind, file, name string) string {
	if file == "" {
		return fmt.Sprintf("%s:%s", kind, name)
	}
	if name == "" {
		return fmt.Sprintf("%s:%s", kind, file)
	}
	return fmt.Sprintf("%s:%s:%s", kind, file, name)
}
