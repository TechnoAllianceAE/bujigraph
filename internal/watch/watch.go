package watch

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

type Runner func(path string) error

func Watch(root string, debounce time.Duration, run Runner) error {
	abs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()

	if err := addRecursive(w, abs); err != nil {
		return err
	}

	if err := run(abs); err != nil {
		fmt.Fprintf(os.Stderr, "initial run: %v\n", err)
	}

	timer := time.NewTimer(time.Hour)
	timer.Stop()
	pending := false
	fmt.Fprintf(os.Stderr, "watching %s (debounce %s) — Ctrl-C to exit\n", abs, debounce)
	for {
		select {
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			if shouldSkip(ev.Name) {
				continue
			}
			if ev.Op&fsnotify.Create != 0 {
				if info, err := os.Stat(ev.Name); err == nil && info.IsDir() {
					_ = addRecursive(w, ev.Name)
				}
			}
			pending = true
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(debounce)
		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			fmt.Fprintf(os.Stderr, "watch err: %v\n", err)
		case <-timer.C:
			if !pending {
				continue
			}
			pending = false
			if err := run(abs); err != nil {
				fmt.Fprintf(os.Stderr, "run: %v\n", err)
			}
		}
	}
}

func addRecursive(w *fsnotify.Watcher, root string) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if shouldSkipDir(d.Name()) {
			return filepath.SkipDir
		}
		_ = w.Add(p)
		return nil
	})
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
}

func shouldSkipDir(name string) bool { return skipDirs[name] }

func shouldSkip(path string) bool {
	base := filepath.Base(path)
	if strings.HasPrefix(base, ".") {
		return true
	}
	if strings.Contains(path, string(filepath.Separator)+"bujigraph-out"+string(filepath.Separator)) {
		return true
	}
	return false
}
