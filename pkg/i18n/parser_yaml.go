package i18n

import (
	"fmt"
	"strings"
)

// parseYAML parses a pure-Go YAML mapping catalog (nested block mappings,
// single/double-quoted strings with escapes, unquoted scalars, and comments).
func parseYAML(data []byte) (parsedCatalog, error) {
	src := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(src, "\n")

	type scope struct {
		indent int
		prefix string
	}
	var stack []scope
	cat := parsedCatalog{
		messages: make(map[string]message, 16),
	}

	for idx, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || trimmed == "---" || trimmed == "..." {
			continue
		}
		indent := 0
		for indent < len(rawLine) && rawLine[indent] == ' ' {
			indent++
		}
		if indent < len(rawLine) && rawLine[indent] == '\t' {
			return parsedCatalog{}, fmt.Errorf("yaml line %d: tabs are not supported for indentation", idx+1)
		}

		colon := findYAMLColon(trimmed)
		if colon <= 0 {
			return parsedCatalog{}, fmt.Errorf("yaml line %d: expected key: value in %q", idx+1, trimmed)
		}
		key := strings.TrimSpace(trimmed[:colon])
		key = unquoteSimple(key)
		rest := strings.TrimSpace(trimmed[colon+1:])

		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		fullKey := key
		if len(stack) > 0 && stack[len(stack)-1].prefix != "" {
			fullKey = stack[len(stack)-1].prefix + "." + key
		}

		if rest == "" {
			stack = append(stack, scope{indent: indent, prefix: fullKey})
			continue
		}
		val, err := parseCatalogScalar(rest)
		if err != nil {
			return parsedCatalog{}, fmt.Errorf("yaml line %d: %w", idx+1, err)
		}
		cat.messages[fullKey] = compileTemplate(val, nil)
	}
	return cat, nil
}

func findYAMLColon(s string) int {
	inSingle, inDouble := false, false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '\\' && inDouble && i+1 < len(s) {
			i++
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
		} else if ch == '"' && !inSingle {
			inDouble = !inDouble
		} else if ch == ':' && !inSingle && !inDouble {
			if i+1 == len(s) || s[i+1] == ' ' || s[i+1] == '\t' {
				return i
			}
		}
	}
	return -1
}

func unquoteSimple(s string) string {
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	return s
}

func parseCatalogScalar(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	if s[0] == '"' {
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			ch := s[i]
			if ch == '\\' && i+1 < len(s) {
				i++
				switch s[i] {
				case 'n':
					b.WriteByte('\n')
				case 'r':
					b.WriteByte('\r')
				case 't':
					b.WriteByte('\t')
				case '"':
					b.WriteByte('"')
				case '\\':
					b.WriteByte('\\')
				default:
					b.WriteByte(s[i])
				}
				continue
			}
			if ch == '"' {
				return b.String(), nil
			}
			b.WriteByte(ch)
		}
		return "", fmt.Errorf("unterminated double-quoted string")
	}
	if s[0] == '\'' {
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			if s[i] == '\'' {
				if i+1 < len(s) && s[i+1] == '\'' {
					b.WriteByte('\'')
					i++
					continue
				}
				return b.String(), nil
			}
			b.WriteByte(s[i])
		}
		return "", fmt.Errorf("unterminated single-quoted string")
	}
	// Strip inline comment outside quotes.
	if idx := strings.Index(s, " #"); idx >= 0 {
		s = s[:idx]
	}
	return strings.TrimSpace(s), nil
}
