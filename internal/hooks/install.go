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
	ClaudeCode  IDE = "claude-code"
	GeminiCLI   IDE = "gemini-cli"
	OpenCode    IDE = "opencode"
	Cursor      IDE = "cursor"
	Codex       IDE = "codex"
	Copilot     IDE = "copilot"
	Aider       IDE = "aider"
	Kiro        IDE = "kiro"
	OpenClaw    IDE = "openclaw"
	FactoryDroid IDE = "droid"
	Trae        IDE = "trae"
	TraeCN      IDE = "trae-cn"
	Hermes      IDE = "hermes"
	Antigravity IDE = "antigravity"
	VSCode      IDE = "vscode"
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
		return filepath.Join(home, ".cursor", "rules"), nil
	case Kiro:
		return filepath.Join(home, ".kiro", "skills", "bujigraph"), nil
	case Codex:
		return filepath.Join(home, ".codex", "skills", "bujigraph"), nil
	case Copilot:
		return filepath.Join(home, ".copilot", "skills", "bujigraph"), nil
	case Aider:
		return filepath.Join(home, ".aider", "skills", "bujigraph"), nil
	case OpenClaw:
		return filepath.Join(home, ".openclaw", "skills", "bujigraph"), nil
	case FactoryDroid:
		return filepath.Join(home, ".factory", "skills", "bujigraph"), nil
	case Trae:
		return filepath.Join(home, ".trae", "skills", "bujigraph"), nil
	case TraeCN:
		return filepath.Join(home, ".trae-cn", "skills", "bujigraph"), nil
	case Hermes:
		return filepath.Join(home, ".hermes", "skills", "bujigraph"), nil
	case Antigravity:
		return filepath.Join(home, ".agents", "skills", "bujigraph"), nil
	case VSCode:
		return filepath.Join(home, ".vscode", "skills", "bujigraph"), nil
	default:
		return "", fmt.Errorf("unknown ide %q", ide)
	}
}
