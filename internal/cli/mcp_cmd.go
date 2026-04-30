package cli

import (
	"context"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/TechnoAllianceAE/bujigraph/internal/mcp"
)

func newMCPCmd() *cobra.Command {
	var graphPath string
	cmd := &cobra.Command{
		Use:   "mcp",
		Short: "Run MCP stdio server exposing graph queries to AI coding tools",
		Long: `Starts a Model Context Protocol server over stdin/stdout.

Tools exposed:
  bujigraph_find        — search nodes by label
  bujigraph_explain     — node + 1-hop neighbors
  bujigraph_path        — shortest path between two concepts
  bujigraph_neighbors   — BFS expansion at given depth
  bujigraph_query       — free-form question over subgraph
  bujigraph_god_nodes   — top connected nodes
  bujigraph_stats       — graph metadata

Hot-reloads when graph.json is rewritten.

Wire to Claude Code, Codex, Cursor by adding an MCP server entry pointing
to this binary. See ` + "`bujigraph install --ide <name>`" + ` for automated setup.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer cancel()
			s := mcp.NewServer(graphPath, cmd.Root().Version)
			return s.Run(ctx)
		},
	}
	cmd.Flags().StringVar(&graphPath, "graph", "bujigraph-out/graph.json", "path to graph.json")
	return cmd
}
