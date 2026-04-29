package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/spf13/cobra"

	"context"

	"github.com/TechnoAllianceAE/bujigraph/internal/build"
	"github.com/TechnoAllianceAE/bujigraph/internal/cache"
	"github.com/TechnoAllianceAE/bujigraph/internal/cluster"
	"github.com/TechnoAllianceAE/bujigraph/internal/export"
	"github.com/TechnoAllianceAE/bujigraph/internal/extract"
	"github.com/TechnoAllianceAE/bujigraph/internal/hooks"
	"github.com/TechnoAllianceAE/bujigraph/internal/ingest"
	"github.com/TechnoAllianceAE/bujigraph/internal/llm"
	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

type runOpts struct {
	out         string
	workers     int
	noLLM       bool
	llmModel    string
	maxFiles    int
	ignore      []string
	langs       []string
	noCluster   bool
	noHTML      bool
	noReport    bool
}

func newRunCmd() *cobra.Command {
	opts := &runOpts{}
	cmd := &cobra.Command{
		Use:   "run [path]",
		Short: "Build knowledge graph from folder",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			return runPipeline(path, opts)
		},
	}
	cmd.Flags().StringVar(&opts.out, "out", "bujigraph-out", "output directory")
	cmd.Flags().IntVar(&opts.workers, "workers", 0, "parallel workers (0 = NumCPU)")
	cmd.Flags().BoolVar(&opts.noLLM, "no-llm", false, "skip LLM extraction (AST only)")
	cmd.Flags().StringVar(&opts.llmModel, "llm-model", "", "Anthropic model id (default: claude-haiku-4-5-20251001)")
	cmd.Flags().IntVar(&opts.maxFiles, "max-files", 0, "limit files processed (0 = unlimited)")
	cmd.Flags().StringSliceVar(&opts.ignore, "ignore", nil, "extra ignore patterns")
	cmd.Flags().StringSliceVar(&opts.langs, "lang", nil, "restrict to specific languages")
	cmd.Flags().BoolVar(&opts.noCluster, "no-cluster", false, "skip community detection")
	cmd.Flags().BoolVar(&opts.noHTML, "no-html", false, "skip graph.html")
	cmd.Flags().BoolVar(&opts.noReport, "no-report", false, "skip GRAPH_REPORT.md")
	return cmd
}

func runPipeline(path string, opts *runOpts) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	workers := opts.workers
	if workers <= 0 {
		workers = runtime.NumCPU()
	}

	files, err := ingest.Walk(ingest.WalkOpts{
		Root:        abs,
		ExtraIgnore: opts.ignore,
		MaxFiles:    opts.maxFiles,
		LangFilter:  opts.langs,
	})
	if err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "scanned %d files\n", len(files))

	outDir := filepath.Join(abs, opts.out)
	c := cache.Open(outDir)

	type result struct {
		file  ingest.File
		nodes []graph.Node
		edges []graph.Edge
		err   error
		hit   bool
	}

	var llmClient *llm.Client
	if !opts.noLLM {
		cl, err := llm.NewClient(opts.llmModel)
		if err != nil {
			fmt.Fprintf(os.Stderr, "LLM disabled: %v\n", err)
		} else {
			llmClient = cl
		}
	}

	jobs := make(chan ingest.File)
	results := make(chan result)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range jobs {
				src, err := os.ReadFile(f.AbsPath)
				if err != nil {
					results <- result{file: f, err: err}
					continue
				}
				sha := cache.Hash(src)

				if ex, ok := extract.For(f.Lang); ok {
					if e, ok := c.Get(cache.AST, sha); ok {
						results <- result{file: f, nodes: e.Nodes, edges: e.Edges, hit: true}
						continue
					}
					nodes, edges, err := ex.Extract(f, src)
					if err != nil {
						results <- result{file: f, err: err}
						continue
					}
					_ = c.Put(cache.AST, &cache.Entry{
						SHA: sha, Path: f.RelPath, Lang: f.Lang,
						Nodes: nodes, Edges: edges,
					})
					results <- result{file: f, nodes: nodes, edges: edges}
					continue
				}

				if (f.Lang == "markdown" || f.Lang == "text") && llmClient != nil {
					if e, ok := c.Get(cache.Semantic, sha); ok {
						results <- result{file: f, nodes: e.Nodes, edges: e.Edges, hit: true}
						continue
					}
					fileNode := graph.Node{
						ID:         "file:" + f.RelPath,
						Label:      f.RelPath,
						Type:       "file",
						SourceFile: f.RelPath,
						Attrs:      map[string]any{"lang": f.Lang},
					}
					nodes, edges, err := llmClient.ExtractConcepts(context.Background(), f, src)
					if err != nil {
						fmt.Fprintf(os.Stderr, "LLM %s: %v\n", f.RelPath, err)
						results <- result{file: f}
						continue
					}
					nodes = append([]graph.Node{fileNode}, nodes...)
					_ = c.Put(cache.Semantic, &cache.Entry{
						SHA: sha, Path: f.RelPath, Lang: f.Lang,
						Nodes: nodes, Edges: edges,
					})
					results <- result{file: f, nodes: nodes, edges: edges}
					continue
				}

				results <- result{file: f}
			}
		}()
	}

	go func() {
		for _, f := range files {
			jobs <- f
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()

	b := build.New(filepath.Base(abs))
	skipped, hits, errs := 0, 0, 0
	for r := range results {
		if r.err != nil {
			fmt.Fprintf(os.Stderr, "extract %s: %v\n", r.file.RelPath, r.err)
			errs++
			continue
		}
		if r.nodes == nil && r.edges == nil {
			skipped++
			continue
		}
		if r.hit {
			hits++
		}
		b.AddNodes(r.nodes)
		b.AddEdges(r.edges)
	}
	g := b.Graph()
	fmt.Fprintf(os.Stderr, "extracted %d nodes / %d edges (cache hits %d, skipped %d, errors %d)\n",
		len(g.Nodes), len(g.Edges), hits, skipped, errs)

	if !opts.noCluster {
		cluster.Detect(g, 1.0)
		fmt.Fprintf(os.Stderr, "clustered into communities\n")
	}

	jsonPath := filepath.Join(outDir, "graph.json")
	if err := export.WriteJSON(g, jsonPath); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s\n", jsonPath)

	if !opts.noHTML {
		htmlPath := filepath.Join(outDir, "graph.html")
		if err := export.WriteHTML(g, htmlPath); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "wrote %s\n", htmlPath)
	}
	if !opts.noReport {
		reportPath := filepath.Join(outDir, "GRAPH_REPORT.md")
		if err := export.WriteReport(g, reportPath); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "wrote %s\n", reportPath)
	}
	return nil
}

func newUpdateCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "update",
		Short: "Incremental refresh — only re-process changed files",
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("update not yet implemented")
		},
	}
}

func newCloneCmd() *cobra.Command {
	var branch, out string
	cmd := &cobra.Command{
		Use:   "clone <github-url>",
		Short: "Clone a public GitHub repo and graph it",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("clone not yet implemented: url=%s branch=%s out=%s", args[0], branch, out)
		},
	}
	cmd.Flags().StringVar(&branch, "branch", "", "git branch")
	cmd.Flags().StringVar(&out, "out", "", "output directory override")
	return cmd
}

func newMergeCmd() *cobra.Command {
	var out string
	cmd := &cobra.Command{
		Use:   "merge-graphs <graph.json>...",
		Short: "Combine multiple graph.json files into one cross-repo graph",
		Args:  cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			merged, err := build.MergeFiles(args, "merged")
			if err != nil {
				return err
			}
			if err := export.WriteJSON(merged, out); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "merged %d graphs → %s (%d nodes / %d edges)\n",
				len(args), out, len(merged.Nodes), len(merged.Edges))
			return nil
		},
	}
	cmd.Flags().StringVarP(&out, "out", "o", "merged.json", "output file")
	return cmd
}

func newInstallCmd() *cobra.Command {
	var ide string
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install bujigraph skill into supported AI coding assistants",
		RunE: func(cmd *cobra.Command, args []string) error {
			if ide == "" {
				ide = "claude-code"
			}
			if err := hooks.Install(hooks.IDE(ide)); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "installed bujigraph skill for %s\n", ide)
			return nil
		},
	}
	cmd.Flags().StringVar(&ide, "ide", "", "claude-code|codex|opencode|cursor|gemini-cli|copilot|aider|kiro")
	return cmd
}

func newServeCmd() *cobra.Command {
	var port int
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Local viz server",
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("serve not yet implemented: port=%d", port)
		},
	}
	cmd.Flags().IntVar(&port, "port", 8765, "listen port")
	return cmd
}

func newWatchCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "watch [path]",
		Short: "Auto-refresh graph on file changes",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("watch not yet implemented")
		},
	}
}

func newWikiCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "wiki",
		Short: "Export graph as a markdown wiki",
		RunE: func(cmd *cobra.Command, args []string) error {
			return fmt.Errorf("wiki not yet implemented")
		},
	}
}
