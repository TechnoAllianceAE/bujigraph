package extract

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	tspy "github.com/smacker/go-tree-sitter/python"

	"github.com/TechnoAllianceAE/bujigraph/internal/ingest"
	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

func init() { Register(&pyExtractor{}) }

type pyExtractor struct{}

func (p *pyExtractor) Lang() string { return "python" }

func (p *pyExtractor) Extract(f ingest.File, src []byte) ([]graph.Node, []graph.Edge, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(tspy.GetLanguage())
	tree, err := parser.ParseCtx(context.Background(), nil, src)
	if err != nil {
		return nil, nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	fileID := nodeID("file", f.RelPath, "")
	fileAttrs := map[string]any{"lang": "python"}
	nodes := []graph.Node{{
		ID:         fileID,
		Label:      f.RelPath,
		Type:       "file",
		SourceFile: f.RelPath,
		Attrs:      fileAttrs,
	}}
	var edges []graph.Edge
	var fileImports []PyImport

	defs := map[string]string{}
	for i := 0; i < int(root.NamedChildCount()); i++ {
		c := root.NamedChild(i)
		switch c.Type() {
		case "function_definition":
			emitPyFunc(c, src, f, fileID, "", &nodes, &edges, defs)
		case "class_definition":
			emitPyClass(c, src, f, fileID, &nodes, &edges, defs)
		case "import_statement", "import_from_statement":
			emitPyImport(c, src, fileID, &nodes, &edges)
			fileImports = append(fileImports, parsePyImports(c, src)...)
		case "decorated_definition":
			def := c.ChildByFieldName("definition")
			if def == nil {
				continue
			}
			switch def.Type() {
			case "function_definition":
				emitPyFunc(def, src, f, fileID, "", &nodes, &edges, defs)
			case "class_definition":
				emitPyClass(def, src, f, fileID, &nodes, &edges, defs)
			}
		}
	}

	if len(fileImports) > 0 {
		fileAttrs["imports"] = pyImportsAttr(fileImports)
	}

	// call edges (same-file resolution)
	walkPy(root, func(n *sitter.Node) {
		if n.Type() != "call" {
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
		case "attribute":
			attr := fn.ChildByFieldName("attribute")
			if attr != nil {
				callee = attr.Content(src)
			}
		default:
			return
		}
		fromID := pyEnclosingDef(n, src, defs)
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

func walkPy(n *sitter.Node, fn func(*sitter.Node)) {
	fn(n)
	for i := 0; i < int(n.NamedChildCount()); i++ {
		walkPy(n.NamedChild(i), fn)
	}
}

func pyEnclosingDef(n *sitter.Node, src []byte, defs map[string]string) string {
	var cls string
	for cur := n.Parent(); cur != nil; cur = cur.Parent() {
		switch cur.Type() {
		case "class_definition":
			if cls == "" {
				cls = childText(cur, "name", src)
			}
		case "function_definition":
			name := childText(cur, "name", src)
			if name == "" {
				continue
			}
			if cls != "" {
				if id, ok := defs[cls+"."+name]; ok {
					return id
				}
			}
			if id, ok := defs[name]; ok {
				return id
			}
		}
	}
	return ""
}

func emitPyFunc(n *sitter.Node, src []byte, f ingest.File, parent, owner string, nodes *[]graph.Node, edges *[]graph.Edge, defs map[string]string) {
	name := childText(n, "name", src)
	if name == "" {
		return
	}
	label := name
	kind := "function"
	relation := "defines"
	if owner != "" {
		label = owner + "." + name
		kind = "method"
		relation = "method"
	}
	id := nodeID(kind, f.RelPath, label)
	*nodes = append(*nodes, graph.Node{
		ID:         id,
		Label:      label,
		Type:       kind,
		SourceFile: f.RelPath,
		StartLine:  int(n.StartPoint().Row) + 1,
		EndLine:    int(n.EndPoint().Row) + 1,
		Attrs:      map[string]any{"docstring": pyDocstring(n, src)},
	})
	*edges = append(*edges, graph.Edge{
		From:     parent,
		To:       id,
		Relation: relation,
		Kind:     graph.Extracted,
	})
	if defs != nil {
		if defs[name] == "" {
			defs[name] = id
		}
		if owner != "" {
			defs[owner+"."+name] = id
		}
	}
}

func emitPyClass(n *sitter.Node, src []byte, f ingest.File, fileID string, nodes *[]graph.Node, edges *[]graph.Edge, defs map[string]string) {
	name := childText(n, "name", src)
	if name == "" {
		return
	}
	id := nodeID("class", f.RelPath, name)
	*nodes = append(*nodes, graph.Node{
		ID:         id,
		Label:      name,
		Type:       "class",
		SourceFile: f.RelPath,
		StartLine:  int(n.StartPoint().Row) + 1,
		EndLine:    int(n.EndPoint().Row) + 1,
		Attrs:      map[string]any{"docstring": pyDocstring(n, src)},
	})
	*edges = append(*edges, graph.Edge{From: fileID, To: id, Relation: "defines", Kind: graph.Extracted})
	if defs != nil && defs[name] == "" {
		defs[name] = id
	}

	if sup := n.ChildByFieldName("superclasses"); sup != nil {
		for i := 0; i < int(sup.NamedChildCount()); i++ {
			base := strings.TrimSpace(sup.NamedChild(i).Content(src))
			if base == "" {
				continue
			}
			baseID := nodeID("class_ref", "", base)
			*nodes = append(*nodes, graph.Node{ID: baseID, Label: base, Type: "class_ref"})
			*edges = append(*edges, graph.Edge{From: id, To: baseID, Relation: "inherits", Kind: graph.Extracted})
		}
	}

	body := n.ChildByFieldName("body")
	if body == nil {
		return
	}
	for i := 0; i < int(body.NamedChildCount()); i++ {
		c := body.NamedChild(i)
		switch c.Type() {
		case "function_definition":
			emitPyFunc(c, src, f, id, name, nodes, edges, defs)
		case "decorated_definition":
			def := c.ChildByFieldName("definition")
			if def != nil && def.Type() == "function_definition" {
				emitPyFunc(def, src, f, id, name, nodes, edges, defs)
			}
		}
	}
}

func emitPyImport(n *sitter.Node, src []byte, fileID string, nodes *[]graph.Node, edges *[]graph.Edge) {
	text := strings.TrimSpace(n.Content(src))
	id := nodeID("import_stmt", fileID, text)
	*nodes = append(*nodes, graph.Node{ID: id, Label: text, Type: "import"})
	*edges = append(*edges, graph.Edge{From: fileID, To: id, Relation: "imports", Kind: graph.Extracted})
}

func pyDocstring(n *sitter.Node, src []byte) string {
	body := n.ChildByFieldName("body")
	if body == nil || body.NamedChildCount() == 0 {
		return ""
	}
	first := body.NamedChild(0)
	if first.Type() != "expression_statement" || first.NamedChildCount() == 0 {
		return ""
	}
	s := first.NamedChild(0)
	if s.Type() != "string" {
		return ""
	}
	return strings.Trim(s.Content(src), "\"' \n\t")
}
