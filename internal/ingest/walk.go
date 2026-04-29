package ingest

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	gitignore "github.com/sabhiram/go-gitignore"
)

type File struct {
	AbsPath string
	RelPath string
	Lang    string
	Size    int64
}

type WalkOpts struct {
	Root        string
	IgnoreFile  string
	ExtraIgnore []string
	MaxFiles    int
	LangFilter  []string
}

// RegisterLang adds an extension → language mapping. Called from init() in
// extractor packages (e.g. markdown) to make non-code files visible to Walk.
func RegisterLang(ext, lang string) { langByExt[ext] = lang }

var langByExt = map[string]string{
	".go":   "go",
	".py":   "python",
	".js":   "javascript",
	".jsx":  "javascript",
	".mjs":  "javascript",
	".cjs":  "javascript",
	".ts":   "typescript",
	".tsx":  "typescript",
	".rs":   "rust",
	".java": "java",
	".c":    "c",
	".h":    "c",
	".cpp":  "cpp",
	".cc":   "cpp",
	".hpp":  "cpp",
	".rb":   "ruby",
	".cs":   "csharp",
	".kt":   "kotlin",
	".scala": "scala",
	".php":  "php",
	".swift": "swift",
	".lua":  "lua",
	".zig":  "zig",
	".ps1":  "powershell",
	".ex":   "elixir",
	".exs":  "elixir",
	".m":    "objc",
	".jl":   "julia",
	".v":    "verilog",
	".sv":   "systemverilog",
	".vue":  "vue",
	".svelte": "svelte",
	".dart": "dart",
}

var skipDirs = map[string]bool{
	".git":          true,
	"node_modules":  true,
	"vendor":        true,
	"dist":          true,
	"build":         true,
	".venv":         true,
	"venv":          true,
	"__pycache__":   true,
	".idea":         true,
	".vscode":       true,
	"bujigraph-out": true,
	"graphify-out":  true,
}

func Walk(opts WalkOpts) ([]File, error) {
	ig, err := loadIgnore(opts.Root, opts.IgnoreFile, opts.ExtraIgnore)
	if err != nil {
		return nil, err
	}

	langSet := map[string]bool{}
	for _, l := range opts.LangFilter {
		langSet[l] = true
	}

	var out []File
	err = filepath.WalkDir(opts.Root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(opts.Root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			if ig != nil && ig.MatchesPath(rel+"/") {
				return filepath.SkipDir
			}
			return nil
		}
		if ig != nil && ig.MatchesPath(rel) {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		lang, ok := langByExt[ext]
		if !ok {
			return nil
		}
		if len(langSet) > 0 && !langSet[lang] {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, File{
			AbsPath: path,
			RelPath: filepath.ToSlash(rel),
			Lang:    lang,
			Size:    info.Size(),
		})
		if opts.MaxFiles > 0 && len(out) >= opts.MaxFiles {
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func loadIgnore(root, file string, extra []string) (*gitignore.GitIgnore, error) {
	var lines []string
	if file == "" {
		file = filepath.Join(root, ".bujigraphignore")
	}
	if b, err := os.ReadFile(file); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			l = strings.TrimSpace(l)
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			lines = append(lines, l)
		}
	}
	lines = append(lines, extra...)
	if len(lines) == 0 {
		return nil, nil
	}
	return gitignore.CompileIgnoreLines(lines...), nil
}
