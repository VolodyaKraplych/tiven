package i18n

import (
	"fmt"
	"strings"
)

// parseTOML parses a pure-Go TOML localization catalog supporting [table] headers,
// dotted keys, basic double-quoted strings with escapes, literal single-quoted strings,
// and '#' comments.
func parseTOML(data []byte) (parsedCatalog, error) {
	src := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(src, "\n")

	table := ""
	cat := parsedCatalog{
		messages: make(map[string]message, 16),
	}

	for idx, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			end := strings.IndexByte(line, ']')
			if end < 0 {
				return parsedCatalog{}, fmt.Errorf("toml line %d: unterminated table header", idx+1)
			}
			table = strings.TrimSpace(line[1:end])
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			return parsedCatalog{}, fmt.Errorf("toml line %d: expected key = value in %q", idx+1, line)
		}
		key := unquoteSimple(strings.TrimSpace(line[:eq]))
		valRaw := strings.TrimSpace(line[eq+1:])
		if key == "" {
			return parsedCatalog{}, fmt.Errorf("toml line %d: empty key", idx+1)
		}

		fullKey := key
		if table != "" {
			fullKey = table + "." + key
		}

		var val string
		var err error
		if strings.HasPrefix(valRaw, "'") {
			end := strings.IndexByte(valRaw[1:], '\'')
			if end < 0 {
				return parsedCatalog{}, fmt.Errorf("toml line %d: unterminated literal string", idx+1)
			}
			val = valRaw[1 : 1+end]
		} else {
			val, err = parseCatalogScalar(valRaw)
			if err != nil {
				return parsedCatalog{}, fmt.Errorf("toml line %d: %w", idx+1, err)
			}
		}
		cat.messages[fullKey] = compileTemplate(val, nil)
	}
	return cat, nil
}
