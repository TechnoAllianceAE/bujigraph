package mcp

import "fmt"

// charsPerToken is a rough heuristic. 4 chars ≈ 1 token for English/code.
const charsPerToken = 4

// Truncate clips s to ~tokenBudget tokens. Returns s unchanged if under budget.
// Adds a sentinel suffix when truncation occurs so the caller knows.
func Truncate(s string, tokenBudget int) string {
	if tokenBudget <= 0 {
		return s
	}
	cap := tokenBudget * charsPerToken
	if len(s) <= cap {
		return s
	}
	return s[:cap] + fmt.Sprintf("\n…truncated at ~%d tokens", tokenBudget)
}
