// Package mcp implements a Model Context Protocol stdio server exposing the
// bujigraph query API as MCP tools. Speaks JSON-RPC 2.0 over stdin/stdout per
// MCP spec 2024-11-05.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"

	"github.com/fsnotify/fsnotify"

	"github.com/TechnoAllianceAE/bujigraph/internal/query"
	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

const protocolVersion = "2024-11-05"
const serverName = "bujigraph"

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

// Server holds the loaded graph and serves MCP requests over stdio.
type Server struct {
	graphPath string
	version   string
	g         atomic.Pointer[graph.Graph]
	writeMu   sync.Mutex
	out       *bufio.Writer
}

// NewServer constructs an MCP server. Call Run to start the read loop.
func NewServer(graphPath, version string) *Server {
	return &Server{graphPath: graphPath, version: version}
}

// Run reads JSON-RPC messages from stdin until ctx is cancelled or stdin
// closes. Hot-reloads graph.json on filesystem write events.
func (s *Server) Run(ctx context.Context) error {
	if err := s.reload(); err != nil {
		// Tolerate missing graph at startup; tools will return errors until
		// it appears (watcher will pick it up).
		fmt.Fprintf(os.Stderr, "bujigraph mcp: initial load failed: %v\n", err)
	}

	stop := s.startWatcher(ctx)
	defer stop()

	s.out = bufio.NewWriter(os.Stdout)
	dec := json.NewDecoder(os.Stdin)
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		var req rpcRequest
		if err := dec.Decode(&req); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		s.handle(ctx, req)
	}
}

func (s *Server) handle(ctx context.Context, req rpcRequest) {
	// Notifications (no id) get no response.
	isNotif := len(req.ID) == 0

	var resp rpcResponse
	resp.JSONRPC = "2.0"
	resp.ID = req.ID

	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": protocolVersion,
			"capabilities": map[string]any{
				"tools": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    serverName,
				"version": s.version,
			},
		}
	case "notifications/initialized", "notifications/cancelled":
		return
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": toolList()}
	case "tools/call":
		out, err := s.callTool(ctx, req.Params)
		if err != nil {
			resp.Result = errorToolResult(err)
		} else {
			resp.Result = out
		}
	default:
		resp.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}

	if isNotif {
		return
	}
	s.write(resp)
}

func (s *Server) write(resp rpcResponse) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	enc := json.NewEncoder(s.out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(resp); err != nil {
		fmt.Fprintf(os.Stderr, "bujigraph mcp: write error: %v\n", err)
		return
	}
	s.out.Flush()
}

// reload re-reads graph.json from disk and atomically swaps the pointer.
func (s *Server) reload() error {
	g, err := query.Load(s.graphPath)
	if err != nil {
		return err
	}
	s.g.Store(g)
	return nil
}

// graph returns the current graph pointer or an error if none loaded.
func (s *Server) graph() (*graph.Graph, error) {
	g := s.g.Load()
	if g == nil {
		return nil, fmt.Errorf("graph not loaded — run `bujigraph run .` first to produce %s", s.graphPath)
	}
	return g, nil
}

// startWatcher reloads the graph whenever graph.json is written. Returns a
// stop function the caller must invoke on shutdown.
func (s *Server) startWatcher(ctx context.Context) func() {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		fmt.Fprintf(os.Stderr, "bujigraph mcp: watcher init failed: %v\n", err)
		return func() {}
	}
	if err := w.Add(s.graphPath); err != nil {
		// Try parent dir — file may not exist yet.
		_ = w.Add(parentDir(s.graphPath))
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if ev.Op&(fsnotify.Write|fsnotify.Create) == 0 {
					continue
				}
				if err := s.reload(); err != nil {
					fmt.Fprintf(os.Stderr, "bujigraph mcp: reload failed: %v\n", err)
				}
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				fmt.Fprintf(os.Stderr, "bujigraph mcp: watcher error: %v\n", err)
			}
		}
	}()
	return func() { _ = w.Close() }
}

func parentDir(p string) string {
	for i := len(p) - 1; i >= 0; i-- {
		if p[i] == '/' || p[i] == '\\' {
			return p[:i]
		}
	}
	return "."
}
