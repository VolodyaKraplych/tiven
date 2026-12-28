package widgets

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

func TestNoHardcodedUIStringsInWidgets(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			val, err := strconv.Unquote(lit.Value)
			if err != nil || val == "AgЇ" {
				return true
			}
			for _, r := range val {
				if unicode.Is(unicode.Cyrillic, r) {
					pos := fset.Position(lit.Pos())
					t.Errorf("%s:%d: hardcoded Cyrillic UI string %q (move to pkg/i18n/locales/*.ftl)", path, pos.Line, val)
					break
				}
			}
			return true
		})
	}
}
