package main

import "strings"

var knownAgents = []string{"claude", "codex", "aider", "goose", "opencode", "gemini", "agy", "amp", "copilot", "cursor-agent"}

// isAgent 看前台程序是不是智能体；claude-xxx、codex_xxx 这类变体也算，agy-ram 这样包一层的脚本也是。
func isAgent(fg string) bool {
	fg = strings.ToLower(fg)
	for _, a := range knownAgents {
		if rest, ok := strings.CutPrefix(fg, a); ok && (rest == "" || rest[0] == '-' || rest[0] == '_') {
			return true
		}
	}
	return false
}
