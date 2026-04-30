package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/TechnoAllianceAE/bujigraph/internal/build"
	"github.com/TechnoAllianceAE/bujigraph/internal/cache"
	"github.com/TechnoAllianceAE/bujigraph/internal/cluster"
	"github.com/TechnoAllianceAE/bujigraph/internal/export"
	"github.com/TechnoAllianceAE/bujigraph/internal/extract"
	"github.com/TechnoAllianceAE/bujigraph/internal/hooks"
	"github.com/TechnoAllianceAE/bujigraph/internal/ingest"
	"github.com/TechnoAllianceAE/bujigraph/internal/llm"
	"github.com/TechnoAllianceAE/bujigraph/internal/serve"
	"github.com/TechnoAllianceAE/bujigraph/internal/watch"
	"github.com/TechnoAllianceAE/bujigraph/internal/wiki"
	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

type runOpts struct {
	out               string
	workers           int
	noLLM             bool
	llmModel          string
	maxFiles          int
	ignore            []string
	langs             []string
	noCluster         bool
	clusterResolution float64
	noHTML            bool
	noReport          bool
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
	cmd.Flags().Float64Var(&opts.clusterResolution, "cluster-resolution", 1.0, "Louvain resolution (lower = bigger communities, higher = more/smaller)")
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

	beforeResolve := len(g.Edges)
	build.ResolveCrossFile(g)
	fmt.Fprintf(os.Stderr, "resolved cross-file calls (%d → %d edges)\n", beforeResolve, len(g.Edges))

	if !opts.noCluster {
		res := opts.clusterResolution
		if res <= 0 {
			res = 1.0
		}
		cluster.Detect(g, res)
		fmt.Fprintf(os.Stderr, "clustered into communities (resolution=%.2f)\n", res)
	}

	jsonPath := filepath.Join(outDir, "graph.json")
	if err := export.WriteJSON(g, jsonPath); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "wrote %s\n", jsonPath)

	if !opts.noHTML {
		htmlPath := filepath.Join(outDir, "graph.html")
		if err := export.WriteHTML(g, htmlPath); err != nil {
			var tooMany *export.ErrTooManyNodes
			if errors.As(err, &tooMany) {
				fmt.Fprintf(os.Stderr, "skipped graph.html: %s\n", tooMany.Error())
			} else {
				return err
			}
		} else {
			fmt.Fprintf(os.Stderr, "wrote %s\n", htmlPath)
		}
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
	opts := &runOpts{}
	cmd := &cobra.Command{
		Use:   "update [path]",
		Short: "Incremental refresh — re-process only changed files (cache hits skip work)",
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
	cmd.Flags().BoolVar(&opts.noLLM, "no-llm", false, "skip LLM extraction")
	cmd.Flags().StringVar(&opts.llmModel, "llm-model", "", "Anthropic model id")
	cmd.Flags().BoolVar(&opts.noCluster, "no-cluster", false, "skip community detection")
	cmd.Flags().BoolVar(&opts.noHTML, "no-html", false, "skip graph.html")
	cmd.Flags().BoolVar(&opts.noReport, "no-report", false, "skip GRAPH_REPORT.md")
	return cmd
}

func newCloneCmd() *cobra.Command {
	var branch, out string
	opts := &runOpts{}
	cmd := &cobra.Command{
		Use:   "clone <github-url>",
		Short: "Clone a public GitHub repo and graph it",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			repoDir, err := cloneRepo(args[0], branch)
			if err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "cloned to %s\n", repoDir)
			if out != "" {
				opts.out = out
			} else if opts.out == "" {
				opts.out = "bujigraph-out"
			}
			return runPipeline(repoDir, opts)
		},
	}
	cmd.Flags().StringVar(&branch, "branch", "", "git branch")
	cmd.Flags().StringVar(&out, "out", "", "output dir override (default <repo>/bujigraph-out)")
	cmd.Flags().BoolVar(&opts.noLLM, "no-llm", false, "skip LLM extraction")
	cmd.Flags().StringVar(&opts.llmModel, "llm-model", "", "Anthropic model id")
	return cmd
}

func cloneRepo(url, branch string) (string, error) {
	owner, repo, err := parseGitHubURL(url)
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dest := filepath.Join(home, ".bujigraph", "repos", owner, repo)
	if _, err := os.Stat(filepath.Join(dest, ".git")); err == nil {
		fmt.Fprintf(os.Stderr, "repo exists at %s, pulling…\n", dest)
		if err := runGit(dest, "pull", "--ff-only"); err != nil {
			return "", err
		}
		return dest, nil
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", err
	}
	args := []string{"clone", "--depth", "1"}
	if branch != "" {
		args = append(args, "--branch", branch)
	}
	args = append(args, url, dest)
	if err := runGit("", args...); err != nil {
		return "", err
	}
	return dest, nil
}

func execCmd(name string, args ...string) *exec.Cmd { return exec.Command(name, args...) }

func runGit(dir string, args ...string) error {
	cmd := execCmd("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func parseGitHubURL(u string) (owner, repo string, err error) {
	s := strings.TrimSuffix(u, ".git")
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	s = strings.TrimPrefix(s, "git@")
	s = strings.TrimPrefix(s, "github.com:")
	s = strings.TrimPrefix(s, "github.com/")
	parts := strings.Split(s, "/")
	if len(parts) < 2 {
		return "", "", fmt.Errorf("not a github URL: %s", u)
	}
	return parts[0], parts[1], nil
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
	var withMCP bool
	var mcpBin string
	var mcpGraph string
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install bujigraph skill into supported AI coding assistants",
		RunE: func(cmd *cobra.Command, args []string) error {
			if ide == "" {
				ide = "claude-code"
			}
			id := hooks.IDE(ide)
			if err := hooks.Install(id); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "installed bujigraph skill for %s\n", ide)
			if withMCP {
				if err := hooks.WireMCP(id, mcpBin, mcpGraph); err != nil {
					return fmt.Errorf("wire mcp: %w", err)
				}
				fmt.Fprintf(os.Stderr, "registered bujigraph MCP server for %s\n", ide)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&ide, "ide", "", "claude-code|codex|opencode|cursor|gemini-cli|copilot|aider|kiro")
	cmd.Flags().BoolVar(&withMCP, "with-mcp", false, "also register bujigraph as an MCP server in the IDE config")
	cmd.Flags().StringVar(&mcpBin, "mcp-bin", "", "path to bujigraph binary (default: current executable)")
	cmd.Flags().StringVar(&mcpGraph, "mcp-graph", "", "path to graph.json (default: bujigraph-out/graph.json)")
	return cmd
}

func newServeCmd() *cobra.Command {
	var port int
	var out string
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Local viz server — serves graph.html + graph.json",
		RunE: func(cmd *cobra.Command, args []string) error {
			return serve.Serve(out, port)
		},
	}
	cmd.Flags().IntVar(&port, "port", 8765, "listen port")
	cmd.Flags().StringVar(&out, "out", "bujigraph-out", "output dir to serve")
	return cmd
}

func newWatchCmd() *cobra.Command {
	opts := &runOpts{}
	var debounceMs int
	cmd := &cobra.Command{
		Use:   "watch [path]",
		Short: "Auto-refresh graph on file changes (fsnotify)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			return watch.Watch(path, time.Duration(debounceMs)*time.Millisecond, func(p string) error {
				return runPipeline(p, opts)
			})
		},
	}
	cmd.Flags().StringVar(&opts.out, "out", "bujigraph-out", "output directory")
	cmd.Flags().BoolVar(&opts.noLLM, "no-llm", true, "skip LLM extraction (default true for watch — too costly)")
	cmd.Flags().BoolVar(&opts.noCluster, "no-cluster", false, "skip community detection")
	cmd.Flags().BoolVar(&opts.noHTML, "no-html", false, "skip graph.html")
	cmd.Flags().BoolVar(&opts.noReport, "no-report", false, "skip GRAPH_REPORT.md")
	cmd.Flags().IntVar(&debounceMs, "debounce", 750, "debounce window in milliseconds")
	return cmd
}

func newWikiCmd() *cobra.Command {
	var out, in string
	cmd := &cobra.Command{
		Use:   "wiki",
		Short: "Export graph as a markdown wiki (one page per community)",
		RunE: func(cmd *cobra.Command, args []string) error {
			b, err := os.ReadFile(in)
			if err != nil {
				return fmt.Errorf("read %s: %w", in, err)
			}
			var g graph.Graph
			if err := json.Unmarshal(b, &g); err != nil {
				return err
			}
			if err := wiki.Write(&g, out); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "wrote wiki to %s\n", out)
			return nil
		},
	}
	cmd.Flags().StringVar(&in, "in", "bujigraph-out/graph.json", "input graph.json")
	cmd.Flags().StringVar(&out, "out", "bujigraph-out/wiki", "output directory")
	return cmd
}

func newClusterOnlyCmd() *cobra.Command {
	var (
		outDir            string
		graphPath         string
		resolution        float64
		noHTML            bool
		noReport          bool
	)
	cmd := &cobra.Command{
		Use:   "cluster-only [path]",
		Short: "Re-run clustering on an existing graph and regenerate outputs",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			base := "."
			if len(args) == 1 {
				base = args[0]
			}
			absBase, err := filepath.Abs(base)
			if err != nil {
				return err
			}

			if graphPath == "" {
				graphPath = filepath.Join(absBase, outDir, "graph.json")
			}
			absGraphPath, err := filepath.Abs(graphPath)
			if err != nil {
				return err
			}
			b, err := os.ReadFile(absGraphPath)
			if err != nil {
				return fmt.Errorf("read %s: %w", absGraphPath, err)
			}
			var g graph.Graph
			if err := json.Unmarshal(b, &g); err != nil {
				return fmt.Errorf("parse %s: %w", absGraphPath, err)
			}
			if len(g.Nodes) == 0 {
				return fmt.Errorf("graph has no nodes: %s", absGraphPath)
			}

			if resolution <= 0 {
				resolution = 1.0
			}
			cluster.Detect(&g, resolution)
			fmt.Fprintf(os.Stderr, "re-clustered %d nodes (resolution=%.2f)\n", len(g.Nodes), resolution)

			targetOut := filepath.Dir(absGraphPath)
			jsonPath := filepath.Join(targetOut, "graph.json")
			if err := export.WriteJSON(&g, jsonPath); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "wrote %s\n", jsonPath)

			if !noHTML {
				htmlPath := filepath.Join(targetOut, "graph.html")
				if err := export.WriteHTML(&g, htmlPath); err != nil {
					var tooMany *export.ErrTooManyNodes
					if errors.As(err, &tooMany) {
						fmt.Fprintf(os.Stderr, "skipped graph.html: %s\n", tooMany.Error())
					} else {
						return err
					}
				} else {
					fmt.Fprintf(os.Stderr, "wrote %s\n", htmlPath)
				}
			}
			if !noReport {
				reportPath := filepath.Join(targetOut, "GRAPH_REPORT.md")
				if err := export.WriteReport(&g, reportPath); err != nil {
					return err
				}
				fmt.Fprintf(os.Stderr, "wrote %s\n", reportPath)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&outDir, "out", "bujigraph-out", "output directory (used when --graph is unset)")
	cmd.Flags().StringVar(&graphPath, "graph", "", "path to existing graph.json (default: <path>/<out>/graph.json)")
	cmd.Flags().Float64Var(&resolution, "cluster-resolution", 1.0, "Louvain resolution (lower = bigger communities, higher = more/smaller)")
	cmd.Flags().BoolVar(&noHTML, "no-html", false, "skip graph.html regeneration")
	cmd.Flags().BoolVar(&noReport, "no-report", false, "skip GRAPH_REPORT.md regeneration")
	return cmd
}
