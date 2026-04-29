package extract

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	tsjs "github.com/smacker/go-tree-sitter/javascript"
	tsts "github.com/smacker/go-tree-sitter/typescript/typescript"
	tstsx "github.com/smacker/go-tree-sitter/typescript/tsx"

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
	nodes := []graph.Node{{
		ID:         fileID,
		Label:      f.RelPath,
		Type:       "file",
		SourceFile: f.RelPath,
		Attrs:      map[string]any{"lang": j.lang},
	}}
	var edges []graph.Edge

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
					edges = append(edges, graph.Edge{From: id, To: mid, Relation: "defines", Kind: graph.Extracted})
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
		case "import_statement":
			src := jsImportSource(n, src)
			if src == "" {
				return
			}
			id := nodeID("import", "", src)
			nodes = append(nodes, graph.Node{ID: id, Label: src, Type: "import"})
			edges = append(edges, graph.Edge{From: fileID, To: id, Relation: "imports", Kind: graph.Extracted})
		}
	})

	return nodes, edges, nil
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
