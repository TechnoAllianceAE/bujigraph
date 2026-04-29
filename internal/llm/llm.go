package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/TechnoAllianceAE/bujigraph/internal/ingest"
	"github.com/TechnoAllianceAE/bujigraph/pkg/graph"
)

const defaultModel = "claude-haiku-4-5-20251001"

type Client struct {
	c     anthropic.Client
	model string
}

func NewClient(model string) (*Client, error) {
	key := os.Getenv("ANTHROPIC_API_KEY")
	if key == "" {
		return nil, fmt.Errorf("ANTHROPIC_API_KEY not set")
	}
	if model == "" {
		model = defaultModel
	}
	return &Client{
		c:     anthropic.NewClient(option.WithAPIKey(key)),
		model: model,
	}, nil
}

type extracted struct {
	Concepts []struct {
		ID         string  `json:"id"`
		Label      string  `json:"label"`
		Type       string  `json:"type"`
		Confidence float64 `json:"confidence"`
	} `json:"concepts"`
	Relations []struct {
		From       string  `json:"from"`
		To         string  `json:"to"`
		Relation   string  `json:"relation"`
		Confidence float64 `json:"confidence"`
	} `json:"relations"`
}

const sysPrompt = `You extract a knowledge graph from a single text document.

Output STRICT JSON: {"concepts":[{"id":"...","label":"...","type":"...","confidence":0.0-1.0}],"relations":[{"from":"id","to":"id","relation":"verb_phrase","confidence":0.0-1.0}]}

Rules:
- ids: snake_case, unique within this document, derived from the label
- types: concept, person, system, decision, requirement, event, place, technology, document_section
- relations: short verb phrases (e.g. depends_on, replaces, motivates, contradicts, defines, references)
- confidence: 1.0 = stated explicitly in text, 0.6-0.9 = strongly implied, < 0.6 = weak inference
- Skip boilerplate, code blocks, license text, navigation chrome
- Return ONLY the JSON object, no prose, no markdown fences

Be selective. 5-25 concepts is typical for a README-sized document.`

func (cl *Client) ExtractConcepts(ctx context.Context, f ingest.File, src []byte) ([]graph.Node, []graph.Edge, error) {
	if len(src) == 0 {
		return nil, nil, nil
	}
	text := string(src)
	if len(text) > 80_000 {
		text = text[:80_000]
	}

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	resp, err := cl.c.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(cl.model),
		MaxTokens: 4096,
		System: []anthropic.TextBlockParam{{Text: sysPrompt}},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(
				fmt.Sprintf("Document: %s\n\n---\n%s", f.RelPath, text),
			)),
		},
	})
	if err != nil {
		return nil, nil, err
	}

	var raw string
	for _, blk := range resp.Content {
		if blk.Type == "text" {
			raw += blk.Text
		}
	}
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "```json")
	raw = strings.TrimPrefix(raw, "```")
	raw = strings.TrimSuffix(raw, "```")
	raw = strings.TrimSpace(raw)

	var ex extracted
	if err := json.Unmarshal([]byte(raw), &ex); err != nil {
		return nil, nil, fmt.Errorf("parse LLM JSON: %w (raw: %s)", err, truncate(raw, 200))
	}

	fileID := "file:" + f.RelPath
	var nodes []graph.Node
	var edges []graph.Edge

	for _, c := range ex.Concepts {
		nid := "concept:" + f.RelPath + ":" + c.ID
		kind := graph.Inferred
		if c.Confidence >= 0.95 {
			kind = graph.Extracted
		} else if c.Confidence < 0.5 {
			kind = graph.Ambiguous
		}
		nodes = append(nodes, graph.Node{
			ID:         nid,
			Label:      c.Label,
			Type:       c.Type,
			SourceFile: f.RelPath,
			Attrs:      map[string]any{"confidence": c.Confidence, "kind": string(kind)},
		})
		edges = append(edges, graph.Edge{
			From:       fileID,
			To:         nid,
			Relation:   "mentions",
			Kind:       kind,
			Confidence: c.Confidence,
		})
	}
	for _, r := range ex.Relations {
		fromID := "concept:" + f.RelPath + ":" + r.From
		toID := "concept:" + f.RelPath + ":" + r.To
		kind := graph.Inferred
		if r.Confidence >= 0.95 {
			kind = graph.Extracted
		} else if r.Confidence < 0.5 {
			kind = graph.Ambiguous
		}
		edges = append(edges, graph.Edge{
			From:       fromID,
			To:         toID,
			Relation:   r.Relation,
			Kind:       kind,
			Confidence: r.Confidence,
		})
	}
	return nodes, edges, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
