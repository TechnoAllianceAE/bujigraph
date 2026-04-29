package hooks

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/TechnoAllianceAE/bujigraph/internal/skill"
)

type IDE string

const (
	ClaudeCode IDE = "claude-code"
	GeminiCLI  IDE = "gemini-cli"
	OpenCode   IDE = "opencode"
	Cursor     IDE = "cursor"
	Codex      IDE = "codex"
	Copilot    IDE = "copilot"
	Aider      IDE = "aider"
	Kiro       IDE = "kiro"
)

func Install(ide IDE) error {
	target, err := skillDir(ide)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}
	return fs.WalkDir(skill.FS, "files", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := skill.FS.ReadFile(path)
		if err != nil {
			return err
		}
		dst := filepath.Join(target, filepath.Base(path))
		return os.WriteFile(dst, b, 0o644)
	})
}

func skillDir(ide IDE) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if cfg := os.Getenv("CLAUDE_CONFIG_DIR"); cfg != "" && ide == ClaudeCode {
		return filepath.Join(cfg, "skills", "bujigraph"), nil
	}
	switch ide {
	case ClaudeCode:
		return filepath.Join(home, ".claude", "skills", "bujigraph"), nil
	case GeminiCLI:
		return filepath.Join(home, ".gemini", "skills", "bujigraph"), nil
	case OpenCode:
		return filepath.Join(home, ".config", "opencode", "skills", "bujigraph"), nil
	case Cursor:
		return filepath.Join(home, ".cursor", "skills", "bujigraph"), nil
	case Kiro:
		return filepath.Join(home, ".kiro", "skills", "bujigraph"), nil
	case Codex, Copilot, Aider:
		return "", fmt.Errorf("ide %q install path not yet configured", ide)
	default:
		return "", fmt.Errorf("unknown ide %q", ide)
	}
}
