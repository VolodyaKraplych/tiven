package i18n

import (
	"fmt"
	"strings"
)

// parseFTL parses a pure-Go subset of Project Fluent (.ftl) files:
//   - # / ## / ### comments and blank lines
//   - -term = value definitions
//   - key = value messages (single-line and indented multi-line)
//   - { -term }, { $var }, and { $var -> [one] ... *[other] ... } selectors
func parseFTL(data []byte) (parsedCatalog, error) {
	src := strings.ReplaceAll(string(data), "\r\n", "\n")
	lines := strings.Split(src, "\n")

	rawTerms := make(map[string]string)
	rawMsgs := make(map[string]string)
	var termOrder []string
	var msgOrder []string

	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			i++
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			i++
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			return parsedCatalog{}, fmt.Errorf("ftl line %d: expected '=' in %q", i+1, trimmed)
		}
		id := strings.TrimSpace(line[:eq])
		val := strings.TrimLeft(line[eq+1:], " \t")

		var b strings.Builder
		b.WriteString(val)
		depth := braceDelta(val)
		isTerm := strings.HasPrefix(id, "-")
		saveMsg := func(key, value string) {
			trimmedVal := strings.TrimSpace(value)
			if tid, ok := strings.CutPrefix(key, "-"); ok {
				if _, exists := rawTerms[tid]; !exists {
					termOrder = append(termOrder, tid)
				}
				rawTerms[tid] = trimmedVal
			} else {
				if _, exists := rawMsgs[key]; !exists {
					msgOrder = append(msgOrder, key)
				}
				rawMsgs[key] = trimmedVal
			}
		}
		i++
		for i < len(lines) {
			next := lines[i]
			nt := strings.TrimSpace(next)
			if nt == "" {
				// Peek ahead to see if continuation follows.
				if depth > 0 || (i+1 < len(lines) && len(lines[i+1]) > 0 && (lines[i+1][0] == ' ' || lines[i+1][0] == '\t') && !strings.HasPrefix(strings.TrimSpace(lines[i+1]), "#")) {
					b.WriteByte('\n')
					i++
					continue
				}
				break
			}
			if depth <= 0 && strings.HasPrefix(nt, "#") {
				break
			}
			if depth <= 0 && next[0] != ' ' && next[0] != '\t' {
				break
			}
			// Message attribute (indented `.attr = value`)
			if !isTerm && depth <= 0 && strings.HasPrefix(nt, ".") {
				if aeq := strings.IndexByte(nt, '='); aeq > 1 {
					attrName := strings.TrimSpace(nt[1:aeq])
					attrVal := strings.TrimLeft(nt[aeq+1:], " \t")
					var ab strings.Builder
					ab.WriteString(attrVal)
					adepth := braceDelta(attrVal)
					i++
					for i < len(lines) {
						an := lines[i]
						ant := strings.TrimSpace(an)
						if ant == "" || (adepth <= 0 && strings.HasPrefix(ant, "#")) || (adepth <= 0 && an[0] != ' ' && an[0] != '\t') || (adepth <= 0 && strings.HasPrefix(ant, ".")) {
							break
						}
						if ab.Len() > 0 {
							ab.WriteByte('\n')
						}
						ab.WriteString(ant)
						adepth += braceDelta(an)
						i++
					}
					saveMsg(id+"."+attrName, ab.String())
					continue
				}
			}
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			if depth > 0 {
				b.WriteString(strings.TrimRight(next, " \t"))
			} else {
				b.WriteString(nt)
			}
			depth += braceDelta(next)
			i++
		}

		saveMsg(id, b.String())
	}

	_ = termOrder
	cat := parsedCatalog{
		terms:    rawTerms,
		messages: make(map[string]message, len(rawMsgs)),
	}
	for _, id := range msgOrder {
		cat.messages[id] = compileTemplate(rawMsgs[id], rawTerms)
	}
	return cat, nil
}

// compileTemplate pre-splits a localized template string into literal and placeholder parts.
// Supports Fluent placeholders ({ $var }, { -term }, { $n -> ... }) as well as
// simple {var} placeholders used in JSON/YAML/TOML catalogs.
func compileTemplate(raw string, terms map[string]string) message {
	if !strings.ContainsRune(raw, '{') {
		return message{static: raw}
	}
	parts := parseTemplateParts(raw, terms)
	if len(parts) == 0 {
		return message{static: raw}
	}
	// Collapse pure-literal parts (e.g. after resolving { -term }) into a single static string.
	allLit := true
	for _, p := range parts {
		if p.kind != partLit {
			allLit = false
			break
		}
	}
	if allLit {
		var b strings.Builder
		for _, p := range parts {
			b.WriteString(p.text)
		}
		return message{static: b.String()}
	}
	return message{dynamic: true, parts: parts}
}

func appendLit(parts []msgPart, s string) []msgPart {
	if s == "" {
		return parts
	}
	if n := len(parts); n > 0 && parts[n-1].kind == partLit {
		parts[n-1].text += s
		return parts
	}
	return append(parts, msgPart{kind: partLit, text: s})
}

func parseTemplateParts(raw string, terms map[string]string) []msgPart {
	var parts []msgPart
	i := 0
	n := len(raw)
	for i < n {
		open := strings.IndexByte(raw[i:], '{')
		if open < 0 {
			parts = appendLit(parts, raw[i:])
			break
		}
		if open > 0 {
			parts = appendLit(parts, raw[i:i+open])
		}
		start := i + open
		closeIdx := findMatchingBrace(raw, start)
		if closeIdx < 0 {
			parts = appendLit(parts, raw[start:])
			break
		}
		expr := strings.TrimSpace(raw[start+1 : closeIdx])
		parts = appendExpr(parts, expr, terms)
		i = closeIdx + 1
	}
	return parts
}

func braceDelta(s string) int {
	d := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '{' {
			d++
		} else if s[i] == '}' {
			d--
		}
	}
	return d
}

func findMatchingBrace(s string, openIdx int) int {
	depth := 0
	for i := openIdx; i < len(s); i++ {
		if s[i] == '{' {
			depth++
		} else if s[i] == '}' {
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func appendExpr(parts []msgPart, expr string, terms map[string]string) []msgPart {
	if expr == "" {
		return parts
	}
	// Selector / plural expression: $var -> [one] ... *[other] ...
	if before, after, ok := strings.Cut(expr, "->"); ok {
		selVar := strings.TrimSpace(before)
		selVar = strings.TrimPrefix(selVar, "$")
		body := after
		variants := parseSelectVariants(body, terms)
		if len(variants) > 0 {
			return append(parts, msgPart{kind: partSelect, text: selVar, variants: variants})
		}
	}
	// Term reference: -brand
	if strings.HasPrefix(expr, "-") {
		tid := strings.TrimSpace(expr[1:])
		if val, ok := terms[tid]; ok {
			return appendLit(parts, val)
		}
		return append(parts, msgPart{kind: partTerm, text: tid})
	}
	// Fluent variable: $name
	if strings.HasPrefix(expr, "$") {
		return append(parts, msgPart{kind: partVar, text: strings.TrimSpace(expr[1:])})
	}
	// Simple JSON/YAML/TOML variable: {name}
	return append(parts, msgPart{kind: partVar, text: expr})
}

func parseSelectVariants(body string, terms map[string]string) []selectVariant {
	var out []selectVariant
	i := 0
	n := len(body)
	for i < n {
		// Skip whitespace between variants.
		for i < n && (body[i] == ' ' || body[i] == '\t' || body[i] == '\n') {
			i++
		}
		if i >= n {
			break
		}
		isDef := false
		if body[i] == '*' {
			isDef = true
			i++
		}
		if i >= n || body[i] != '[' {
			break
		}
		kEnd := strings.IndexByte(body[i+1:], ']')
		if kEnd < 0 {
			break
		}
		key := strings.TrimSpace(body[i+1 : i+1+kEnd])
		i = i + 1 + kEnd + 1

		// Read variant pattern until next unnested '[' or '*[' or end.
		valStart := i
		depth := 0
		for i < n {
			ch := body[i]
			if ch == '{' {
				depth++
				i++
				continue
			}
			if ch == '}' {
				if depth > 0 {
					depth--
				}
				i++
				continue
			}
			if depth == 0 && (ch == '[' || (ch == '*' && i+1 < n && body[i+1] == '[')) {
				break
			}
			i++
		}
		valRaw := strings.TrimSpace(body[valStart:i])
		out = append(out, selectVariant{
			key:       key,
			isDefault: isDef,
			parts:     parseTemplateParts(valRaw, terms),
		})
	}
	return out
}
