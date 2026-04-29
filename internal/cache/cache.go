package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

type Namespace string

const (
	AST      Namespace = "ast"
	Semantic Namespace = "semantic"
)

type Cache struct {
	root string
}

type Entry struct {
	SHA   string       `json:"sha"`
	Path  string       `json:"path"`
	Lang  string       `json:"lang"`
	Nodes []graph.Node `json:"nodes"`
	Edges []graph.Edge `json:"edges"`
}

func Open(outDir string) *Cache {
	return &Cache{root: filepath.Join(outDir, "cache")}
}

func (c *Cache) dir(ns Namespace) string {
	return filepath.Join(c.root, string(ns))
}

func (c *Cache) legacyDir() string { return c.root }

func Hash(content []byte) string {
	h := sha256.Sum256(content)
	return hex.EncodeToString(h[:])
}

func (c *Cache) keyPath(ns Namespace, sha string) string {
	return filepath.Join(c.dir(ns), sha[:2], sha+".json")
}

func (c *Cache) Get(ns Namespace, sha string) (*Entry, bool) {
	if e, ok := readEntry(c.keyPath(ns, sha)); ok {
		return e, true
	}
	if e, ok := readEntry(filepath.Join(c.legacyDir(), sha[:2], sha+".json")); ok {
		return e, true
	}
	return nil, false
}

func (c *Cache) Put(ns Namespace, e *Entry) error {
	p := c.keyPath(ns, e.SHA)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	if err := enc.Encode(e); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func readEntry(path string) (*Entry, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false
		}
		return nil, false
	}
	var e Entry
	if err := json.Unmarshal(b, &e); err != nil {
		return nil, false
	}
	return &e, true
}
