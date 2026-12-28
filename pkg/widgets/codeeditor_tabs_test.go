package widgets

import (
	"bytes"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestCodeEditorTabStopsAndHitTest(t *testing.T) {
	ce := NewCodeEditor("go", "\tfor\n\t\tfmt\na\tb\nab\tc\nabcd\te")
	if ce.TabSize != 4 {
		t.Fatalf("default TabSize = %d, want 4", ce.TabSize)
	}

	cases := []struct {
		line string
		col  int
		want int
	}{
		{"\tfor", 0, 0},
		{"\tfor", 1, 4},
		{"\tfor", 4, 7},
		{"\t\tfmt", 1, 4},
		{"\t\tfmt", 2, 8},
		{"a\tb", 1, 1},
		{"a\tb", 2, 4},
		{"ab\tc", 2, 2},
		{"ab\tc", 3, 4},
		{"abcd\te", 4, 4},
		{"abcd\te", 5, 8},
	}
	for _, tc := range cases {
		if got := ce.visualCol([]rune(tc.line), tc.col); got != tc.want {
			t.Fatalf("TabSize=4 visualCol(%q, %d) = %d, want %d", tc.line, tc.col, got, tc.want)
		}
	}

	const charW = float32(8.0)
	if got := ce.runeColFromVisual([]rune("\tfor"), 0, charW); got != 0 {
		t.Fatalf("runeColFromVisual start = %d, want 0", got)
	}
	if got := ce.runeColFromVisual([]rune("\tfor"), 1.0*charW, charW); got != 0 {
		t.Fatalf("runeColFromVisual left half of tab = %d, want 0", got)
	}
	if got := ce.runeColFromVisual([]rune("\tfor"), 2.5*charW, charW); got != 1 {
		t.Fatalf("runeColFromVisual right half of tab = %d, want 1", got)
	}
	if got := ce.runeColFromVisual([]rune("\tfor"), 4.2*charW, charW); got != 1 {
		t.Fatalf("runeColFromVisual at 'f' = %d, want 1", got)
	}
	if got := ce.runeColFromVisual([]rune("\tfor"), 5.2*charW, charW); got != 2 {
		t.Fatalf("runeColFromVisual at 'o' = %d, want 2", got)
	}

	// TabSize = 2 check.
	ce.TabSize = 2
	if got := ce.visualCol([]rune("\t\tfmt"), 2); got != 4 {
		t.Fatalf("TabSize=2 visualCol(\\t\\tfmt, 2) = %d, want 4", got)
	}
	if got := ce.visualCol([]rune("a\tb"), 2); got != 2 {
		t.Fatalf("TabSize=2 visualCol(a\\tb, 2) = %d, want 2", got)
	}
	if got := ce.visualCol([]rune("ab\tc"), 3); got != 4 {
		t.Fatalf("TabSize=2 visualCol(ab\\tc, 3) = %d, want 4", got)
	}
	ce.TabSize = 4

	// Mouse click Update + arrow navigation + Shift+Right selection across tab.
	r := core.Rect{X: 0, Y: 0, W: 480, H: 180}
	cw, _ := render.MeasureText("M", core.FontMono, ce.FontSize, 1.0)
	if cw < 4 {
		cw = 7.8
	}
	textOriginX := r.X + 2 + 44 + 10
	// Click right after the first tab on line 0 ("\tfor").
	clickIn := core.InputSnapshot{
		MouseX:    int(textOriginX + 4.1*cw),
		MouseY:    int(r.Y + 14),
		MouseDown: true,
	}
	ce.Update(r, &clickIn, 1.0)
	if ce.CursorLine != 0 || ce.CursorCol != 1 {
		t.Fatalf("click after tab landed at line=%d col=%d, want 0,1", ce.CursorLine, ce.CursorCol)
	}
	// Release mouse, press Left to jump before tab, then Shift+Right to select tab.
	ce.Update(r, &core.InputSnapshot{}, 1.0)
	ce.Update(r, &core.InputSnapshot{KeyPressed: core.KeyLeft}, 1.0)
	if ce.CursorCol != 0 {
		t.Fatalf("KeyLeft across tab got col=%d, want 0", ce.CursorCol)
	}
	ce.Update(r, &core.InputSnapshot{KeyPressed: core.KeyRight, Mods: core.ModShift}, 1.0)
	if ce.CursorCol != 1 || ce.SelectedText() != "\t" {
		t.Fatalf("Shift+Right across tab: col=%d sel=%q, want 1 and \"\\t\"", ce.CursorCol, ce.SelectedText())
	}

	// Draw must emit zero raw '\t' bytes into UIBuilder text buffer.
	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	ce.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent)
	if bytes.IndexByte(u.TextBuf(), '\t') >= 0 {
		t.Fatal("CodeEditor.Draw emitted raw tab byte into UIBuilder text buffer")
	}
}
