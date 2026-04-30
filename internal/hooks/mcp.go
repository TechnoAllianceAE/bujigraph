package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// MCPEntry represents one MCP server registration: a command + args invoked
// over stdio by the host AI tool.
type MCPEntry struct {
	Command string   `json:"command"`
	Args    []string `json:"args"`
}

// WireMCP installs an MCP server entry into the IDE's configuration so the
// agent can call bujigraph tools (find/explain/path/etc.) over stdio. binPath
// defaults to the running bujigraph binary; graphPath defaults to
// "bujigraph-out/graph.json".
func WireMCP(ide IDE, binPath, graphPath string) error {
	if binPath == "" {
		b, err := os.Executable()
		if err != nil {
			return fmt.Errorf("resolve binary path: %w", err)
		}
		binPath = b
	}
	if graphPath == "" {
		graphPath = "bujigraph-out/graph.json"
	}
	entry := MCPEntry{
		Command: binPath,
		Args:    []string{"mcp", "--graph", graphPath},
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	switch ide {
	case ClaudeCode:
		return wireClaudeCode(home, entry)
	case Codex:
		return wireCodex(home, entry)
	case Cursor:
		return wireCursor(home, entry)
	case GeminiCLI:
		return wireGeminiCLI(home, entry)
	default:
		return fmt.Errorf("MCP auto-wiring not implemented for %s — add manually to your IDE's MCP config", ide)
	}
}

// --- Claude Code ---

// wireClaudeCode prefers the official `claude mcp add` CLI when available so
// we stay forward-compatible with config-format changes. Falls back to direct
// JSON edit of ~/.claude.json under "mcpServers.bujigraph".
func wireClaudeCode(home string, e MCPEntry) error {
	if _, err := exec.LookPath("claude"); err == nil {
		args := []string{"mcp", "add", "--scope", "user", "bujigraph", e.Command, "--"}
		args = append(args, e.Args...)
		cmd := exec.Command("claude", args...)
		cmd.Stdout = os.Stderr
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err == nil {
			return nil
		}
		// fall through to JSON edit on CLI failure
	}
	return upsertJSONServer(filepath.Join(home, ".claude.json"), "mcpServers", "bujigraph", e)
}

// --- Cursor ---

func wireCursor(home string, e MCPEntry) error {
	return upsertJSONServer(filepath.Join(home, ".cursor", "mcp.json"), "mcpServers", "bujigraph", e)
}

// --- Gemini CLI ---

func wireGeminiCLI(home string, e MCPEntry) error {
	return upsertJSONServer(filepath.Join(home, ".gemini", "settings.json"), "mcpServers", "bujigraph", e)
}

// --- Codex (TOML) ---

func wireCodex(home string, e MCPEntry) error {
	return upsertCodexTOML(filepath.Join(home, ".codex", "config.toml"), "bujigraph", e)
}

// upsertJSONServer reads path (creating it if missing), inserts/replaces
// data[topKey][serverName] = entry, and writes the result with stable indent.
func upsertJSONServer(path, topKey, serverName string, entry MCPEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	var root map[string]any
	b, err := os.ReadFile(path)
	switch {
	case err == nil && len(b) > 0:
		if err := json.Unmarshal(b, &root); err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
	case err != nil && !os.IsNotExist(err):
		return err
	}
	if root == nil {
		root = map[string]any{}
	}

	servers, _ := root[topKey].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}
	servers[serverName] = map[string]any{
		"command": entry.Command,
		"args":    entry.Args,
	}
	root[topKey] = servers

	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o644)
}

// upsertCodexTOML mutates ~/.codex/config.toml so [mcp_servers.<name>] reflects
// entry. Replaces an existing block in-place; appends a new one if absent.
// Hand-rolled to avoid pulling in a TOML dependency for one stanza.
func upsertCodexTOML(path, name string, entry MCPEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	existing, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	content := string(existing)

	header := fmt.Sprintf("[mcp_servers.%s]", name)
	block := buildCodexBlock(header, entry)

	// Locate "[mcp_servers.<name>]" at line start. RE2 lacks lookahead so
	// scan manually: from the header line, advance until the next line that
	// begins with "[" (next TOML section) or EOF.
	if start := findHeaderStart(content, header); start >= 0 {
		end := findNextSectionStart(content, start+len(header))
		content = content[:start] + block + content[end:]
	} else {
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		if content != "" {
			content += "\n"
		}
		content += block
	}

	return os.WriteFile(path, []byte(content), 0o644)
}

// findHeaderStart returns the byte offset of header at the start of a line,
// or -1 if not found.
func findHeaderStart(content, header string) int {
	for i := 0; i < len(content); {
		if strings.HasPrefix(content[i:], header) {
			rest := content[i+len(header):]
			if rest == "" || rest[0] == '\n' || rest[0] == '\r' {
				return i
			}
		}
		nl := strings.IndexByte(content[i:], '\n')
		if nl < 0 {
			return -1
		}
		i += nl + 1
	}
	return -1
}

// findNextSectionStart scans from offset for the next line beginning with "["
// (the next TOML section). Returns len(content) if none found.
func findNextSectionStart(content string, offset int) int {
	for i := offset; i < len(content); {
		nl := strings.IndexByte(content[i:], '\n')
		if nl < 0 {
			return len(content)
		}
		next := i + nl + 1
		if next < len(content) && content[next] == '[' {
			return next
		}
		i = next
	}
	return len(content)
}

func buildCodexBlock(header string, e MCPEntry) string {
	var b strings.Builder
	b.WriteString(header)
	b.WriteByte('\n')
	fmt.Fprintf(&b, "command = %q\n", e.Command)
	b.WriteString("args = [")
	for i, a := range e.Args {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "%q", a)
	}
	b.WriteString("]\n")
	return b.String()
}
