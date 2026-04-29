package serve

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

func Serve(outDir string, port int) error {
	abs, err := filepath.Abs(outDir)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(abs, "graph.html")); err != nil {
		return fmt.Errorf("graph.html not found in %s — run `bujigraph .` first", abs)
	}
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir(abs)))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	addr := fmt.Sprintf(":%d", port)
	fmt.Fprintf(os.Stderr, "serving %s on http://localhost%s\n", abs, addr)
	return http.ListenAndServe(addr, mux)
}
