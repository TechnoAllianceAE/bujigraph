package extract

import (
	"context"
	"strings"

	sitter "github.com/smacker/go-tree-sitter"
	tsc "github.com/smacker/go-tree-sitter/c"
	tscpp "github.com/smacker/go-tree-sitter/cpp"
	tscs "github.com/smacker/go-tree-sitter/csharp"
	tselixir "github.com/smacker/go-tree-sitter/elixir"
	tsjava "github.com/smacker/go-tree-sitter/java"
	tskt "github.com/smacker/go-tree-sitter/kotlin"
	tslua "github.com/smacker/go-tree-sitter/lua"
	tsphp "github.com/smacker/go-tree-sitter/php"
	tsrb "github.com/smacker/go-tree-sitter/ruby"
	tsrust "github.com/smacker/go-tree-sitter/rust"
	tsscala "github.com/smacker/go-tree-sitter/scala"
	tsswift "github.com/smacker/go-tree-sitter/swift"

	"github.com/TechnoAllianceAE/bujigraph/internal/ingest"
	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

// genericExtractor is a thin tree-sitter walker driven by a per-language spec.
// It captures top-level definitions: structs/classes/funcs/methods + imports.
// Not as deep as graphify but good enough for graph topology + community
// detection on these languages until per-lang refinement lands.
type genericSpec struct {
	lang      string
	grammar   *sitter.Language
	classKind string
	classNode []string
	funcNode  []string
	importNode []string
	nameField string
}

type genericExtractor struct{ s genericSpec }

func init() {
	Register(&genericExtractor{s: genericSpec{
		lang:       "rust",
		grammar:    tsrust.GetLanguage(),
		classKind:  "struct",
		classNode:  []string{"struct_item", "enum_item", "trait_item", "impl_item"},
		funcNode:   []string{"function_item"},
		importNode: []string{"use_declaration"},
		nameField:  "name",
	}})
	Register(&genericExtractor{s: genericSpec{
		lang:       "java",
		grammar:    tsjava.GetLanguage(),
		classKind:  "class",
		classNode:  []string{"class_declaration", "interface_declaration", "enum_declaration"},
		funcNode:   []string{"method_declaration", "constructor_declaration"},
		importNode: []string{"import_declaration"},
		nameField:  "name",
	}})
	Register(&genericExtractor{s: genericSpec{
		lang:       "ruby",
		grammar:    tsrb.GetLanguage(),
		classKind:  "class",
		classNode:  []string{"class", "module"},
		funcNode:   []string{"method", "singleton_method"},
		importNode: []string{},
		nameField:  "name",
	}})
	Register(&genericExtractor{s: genericSpec{
		lang:       "c",
		grammar:    tsc.GetLanguage(),
		classKind:  "struct",
		classNode:  []string{"struct_specifier", "union_specifier", "enum_specifier"},
		funcNode:   []string{"function_definition"},
		importNode: []string{"preproc_include"},
		nameField:  "name",
	}})
	Register(&genericExtractor{s: genericSpec{
		lang:       "cpp",
		grammar:    tscpp.GetLanguage(),
		classKind:  "class",
		classNode:  []string{"class_specifier", "struct_specifier", "union_specifier", "enum_specifier"},
		funcNode:   []string{"function_definition"},
		importNode: []string{"preproc_include"},
		nameField:  "name",
	}})
	Register(&genericExtractor{s: genericSpec{
		lang:       "csharp",
		grammar:    tscs.GetLanguage(),
		classKind:  "class",
		classNode:  []string{"class_declaration", "interface_declaration", "struct_declaration", "enum_declaration", "record_declaration"},
		funcNode:   []string{"method_declaration", "constructor_declaration"},
		importNode: []string{"using_directive"},
		nameField:  "name",
	}})
	Register(&genericExtractor{s: genericSpec{
		lang:       "kotlin",
		grammar:    tskt.GetLanguage(),
		classKind:  "class",
		classNode:  []string{"class_declaration", "object_declaration"},
		funcNode:   []string{"function_declaration"},
		importNode: []string{"import_header"},
		nameField:  "",
	}})
	Register(&genericExtractor{s: genericSpec{
		lang:       "scala",
		grammar:    tsscala.GetLanguage(),
		classKind:  "class",
		classNode:  []string{"class_definition", "object_definition", "trait_definition"},
		funcNode:   []string{"function_definition"},
		importNode: []string{"import_declaration"},
		nameField:  "name",
	}})
	Register(&genericExtractor{s: genericSpec{
		lang:       "php",
		grammar:    tsphp.GetLanguage(),
		classKind:  "class",
		classNode:  []string{"class_declaration", "interface_declaration", "trait_declaration"},
		funcNode:   []string{"function_definition", "method_declaration"},
		importNode: []string{"namespace_use_declaration"},
		nameField:  "name",
	}})
	Register(&genericExtractor{s: genericSpec{
		lang:       "swift",
		grammar:    tsswift.GetLanguage(),
		classKind:  "class",
		classNode:  []string{"class_declaration", "protocol_declaration"},
		funcNode:   []string{"function_declaration"},
		importNode: []string{"import_declaration"},
		nameField:  "name",
	}})
	Register(&genericExtractor{s: genericSpec{
		lang:       "lua",
		grammar:    tslua.GetLanguage(),
		classKind:  "class",
		classNode:  []string{},
		funcNode:   []string{"function_declaration", "local_function"},
		importNode: []string{},
		nameField:  "name",
	}})
	Register(&genericExtractor{s: genericSpec{
		lang:       "elixir",
		grammar:    tselixir.GetLanguage(),
		classKind:  "module",
		classNode:  []string{},
		funcNode:   []string{},
		importNode: []string{},
		nameField:  "",
	}})
}

func (g *genericExtractor) Lang() string { return g.s.lang }

func (g *genericExtractor) Extract(f ingest.File, src []byte) ([]graph.Node, []graph.Edge, error) {
	parser := sitter.NewParser()
	parser.SetLanguage(g.s.grammar)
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
		Attrs:      map[string]any{"lang": g.s.lang},
	}}
	var edges []graph.Edge

	classSet := setOf(g.s.classNode)
	funcSet := setOf(g.s.funcNode)
	importSet := setOf(g.s.importNode)

	walk(root, src, func(n *sitter.Node) {
		t := n.Type()
		switch {
		case classSet[t]:
			name := childText(n, g.s.nameField, src)
			if name == "" {
				name = firstIdentifier(n, src)
			}
			if name == "" {
				return
			}
			id := nodeID(g.s.classKind, f.RelPath, name)
			nodes = append(nodes, graph.Node{
				ID: id, Label: name, Type: g.s.classKind,
				SourceFile: f.RelPath,
				StartLine:  int(n.StartPoint().Row) + 1,
				EndLine:    int(n.EndPoint().Row) + 1,
			})
			edges = append(edges, graph.Edge{From: fileID, To: id, Relation: "defines", Kind: graph.Extracted})
		case funcSet[t]:
			name := childText(n, g.s.nameField, src)
			if name == "" {
				name = firstIdentifier(n, src)
			}
			if name == "" {
				return
			}
			kind := "function"
			id := nodeID(kind, f.RelPath, name)
			nodes = append(nodes, graph.Node{
				ID: id, Label: name, Type: kind,
				SourceFile: f.RelPath,
				StartLine:  int(n.StartPoint().Row) + 1,
				EndLine:    int(n.EndPoint().Row) + 1,
			})
			edges = append(edges, graph.Edge{From: fileID, To: id, Relation: "defines", Kind: graph.Extracted})
		case importSet[t]:
			text := strings.TrimSpace(n.Content(src))
			if text == "" {
				return
			}
			id := nodeID("import", "", text)
			nodes = append(nodes, graph.Node{ID: id, Label: text, Type: "import"})
			edges = append(edges, graph.Edge{From: fileID, To: id, Relation: "imports", Kind: graph.Extracted})
		}
	})

	return nodes, edges, nil
}

func setOf(s []string) map[string]bool {
	m := make(map[string]bool, len(s))
	for _, x := range s {
		m[x] = true
	}
	return m
}

func firstIdentifier(n *sitter.Node, src []byte) string {
	for i := 0; i < int(n.NamedChildCount()); i++ {
		c := n.NamedChild(i)
		t := c.Type()
		if t == "identifier" || t == "type_identifier" || t == "constant" || t == "scoped_identifier" {
			return c.Content(src)
		}
	}
	return ""
}
