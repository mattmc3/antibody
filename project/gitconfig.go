package project

import (
	"strings"
)

// gitConfigValue reads section.key from a clone's .git/config without
// spawning git, so a matching clone stays cheap to load. It covers what
// `git config` writes: plain [section] headers, quoting, and escapes. The
// last value wins, as with `git config --get`.
func gitConfigValue(folder, section, key string) string {
	value := ""
	inSection := false
	for line := range strings.Lines(readGitFile(folder, "config")) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"))
			inSection = strings.EqualFold(name, section)
			continue
		}
		if !inSection {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), key) {
			value = parseConfigValue(v)
		}
	}
	return value
}

// parseConfigValue unquotes a config value and drops a trailing comment.
func parseConfigValue(raw string) string {
	var b strings.Builder
	quoted := false
	pending := ""
	raw = strings.TrimSpace(raw)
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c == '\\' && i+1 < len(raw):
			i++
			b.WriteString(pending)
			pending = ""
			switch raw[i] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte(raw[i])
			}
		case c == '"':
			b.WriteString(pending)
			pending = ""
			quoted = !quoted
		case !quoted && (c == '#' || c == ';'):
			return b.String()
		case !quoted && (c == ' ' || c == '\t'):
			// Unquoted whitespace only counts when more value follows.
			pending += string(c)
		default:
			b.WriteString(pending)
			pending = ""
			b.WriteByte(c)
		}
	}
	return b.String()
}
