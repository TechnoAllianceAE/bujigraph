package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/TechnoAllianceAE/bujigraph/internal/query"
)

func newPathCmd() *cobra.Command {
	var graphPath string
	cmd := &cobra.Command{
		Use:   "path \"A\" \"B\"",
		Short: "Shortest path between two nodes (BFS, undirected)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			g, err := query.Load(graphPath)
			if err != nil {
				return err
			}
			path, err := query.Path(g, args[0], args[1])
			if err != nil {
				return err
			}
			for i, n := range path {
				if i > 0 {
					fmt.Print(" → ")
				}
				fmt.Printf("%s [%s]", n.Label, n.Type)
			}
			fmt.Println()
			return nil
		},
	}
	cmd.Flags().StringVar(&graphPath, "graph", "bujigraph-out/graph.json", "path to graph.json")
	return cmd
}

func newExplainCmd() *cobra.Command {
	var graphPath string
	cmd := &cobra.Command{
		Use:   "explain \"X\"",
		Short: "Explain a node by listing its 1-hop neighbors and edge relations",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g, err := query.Load(graphPath)
			if err != nil {
				return err
			}
			target, nbs, err := query.Explain(g, args[0])
			if err != nil {
				return err
			}
			fmt.Printf("%s [%s]\n", target.Label, target.Type)
			if target.SourceFile != "" {
				fmt.Printf("  source: %s", target.SourceFile)
				if target.StartLine > 0 {
					fmt.Printf(" (lines %d–%d)", target.StartLine, target.EndLine)
				}
				fmt.Println()
			}
			fmt.Printf("  community: %d\n", target.Community)
			out, in := []query.Neighbor{}, []query.Neighbor{}
			for _, nb := range nbs {
				if nb.Direction == "out" {
					out = append(out, nb)
				} else {
					in = append(in, nb)
				}
			}
			if len(out) > 0 {
				fmt.Println("\nOutgoing:")
				for _, nb := range out {
					fmt.Printf("  -%s-> %s [%s]\n", nb.Relation, nb.Node.Label, nb.Node.Type)
				}
			}
			if len(in) > 0 {
				fmt.Println("\nIncoming:")
				for _, nb := range in {
					fmt.Printf("  <-%s- %s [%s]\n", nb.Relation, nb.Node.Label, nb.Node.Type)
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&graphPath, "graph", "bujigraph-out/graph.json", "path to graph.json")
	return cmd
}

func newFindCmd() *cobra.Command {
	var graphPath string
	cmd := &cobra.Command{
		Use:   "find \"query\"",
		Short: "Search nodes by label or id (substring + degree-ranked)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g, err := query.Load(graphPath)
			if err != nil {
				return err
			}
			hits := query.Find(g, args[0])
			if len(hits) == 0 {
				fmt.Println("(no matches)")
				return nil
			}
			for _, n := range hits {
				fmt.Printf("%s [%s]", n.Label, n.Type)
				if n.SourceFile != "" {
					fmt.Printf("  %s", n.SourceFile)
					if n.StartLine > 0 {
						fmt.Printf(":%d", n.StartLine)
					}
				}
				fmt.Println()
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&graphPath, "graph", "bujigraph-out/graph.json", "path to graph.json")
	return cmd
}
