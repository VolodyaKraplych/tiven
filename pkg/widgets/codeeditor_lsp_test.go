package widgets

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestCodeEditorLSPDiagnosticsHoverCompletionAndIME(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	ce := NewCodeEditor("go", "package main\nfunc main() {\n\tPr\n}")
	ce.Focused = true
	ce.CursorLine = 2
	ce.CursorCol = 3
	r := core.Rect{X: 0, Y: 0, W: 560, H: 260}

	ce.SetDiagnostics([]EditorDiagnostic{
		{Line: 2, StartCol: 1, EndCol: 3, Severity: DiagError, Message: "undefined: Pr"},
		{Line: 1, StartCol: 5, EndCol: 9, Severity: DiagWarning, Message: "unused hint"},
	})
	ce.SetHover("func Println(a ...any)\nreturns n, err", 2, 1)

	reqCalled := false
	ce.OnCompletionRequest = func(line, col int) {
		reqCalled = true
		ce.SetCompletions([]EditorCompletion{
			{Label: "Println", Detail: "func(a ...any)", InsertText: "Println"},
			{Label: "Printf", Detail: "func(format string, a ...any)", InsertText: "Printf"},
		}, true)
	}

	// Trigger completion request via Ctrl+Space
	in := core.InputSnapshot{Mods: core.ModCtrl, KeyPressed: ' '}
	ce.Update(r, &in, 1.0)
	if !reqCalled || !ce.CompletionOpen || len(ce.Completions) != 2 {
		t.Fatalf("expected completion popup open after Ctrl+Space (req=%v open=%v len=%d)",
			reqCalled, ce.CompletionOpen, len(ce.Completions))
	}

	// Navigate down -> wrap -> accept with Enter
	in = core.InputSnapshot{KeyPressed: core.KeyDown}
	ce.Update(r, &in, 1.0)
	if ce.CompletionIdx != 1 {
		t.Fatalf("expected CompletionIdx=1 after KeyDown, got %d", ce.CompletionIdx)
	}
	in = core.InputSnapshot{KeyPressed: core.KeyUp}
	ce.Update(r, &in, 1.0)
	if ce.CompletionIdx != 0 {
		t.Fatalf("expected CompletionIdx=0 after KeyUp, got %d", ce.CompletionIdx)
	}

	changedText := ""
	ce.OnChange = func(txt string) { changedText = txt }
	in = core.InputSnapshot{KeyPressed: core.KeyEnter}
	changed, _ := ce.Update(r, &in, 1.0)
	if !changed || ce.CompletionOpen {
		t.Fatalf("expected completion accept to change buffer and close popup")
	}
	if ce.LineText(2) != "\tPrintln" || changedText == "" {
		t.Fatalf("unexpected line after completion accept: %q (onChange=%q)", ce.LineText(2), changedText)
	}

	// Esc dismisses open completion popup
	ce.SetCompletions([]EditorCompletion{{Label: "Print"}}, true)
	in = core.InputSnapshot{KeyPressed: core.KeyEsc}
	ce.Update(r, &in, 1.0)
	if ce.CompletionOpen {
		t.Fatal("expected Esc to close completion popup")
	}

	// IME preedit updates and renders with 0 allocs/op when steady
	in = core.InputSnapshot{PreeditUTF8: "ok"}
	ce.Update(r, &in, 1.0)
	if ce.preeditText != "ok" {
		t.Fatalf("expected preeditText='ok', got %q", ce.preeditText)
	}

	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	ce.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent)
	if ce.CaretRect().W <= 0 {
		t.Fatal("expected valid CaretRect after Draw")
	}

	// Verify 0 allocs/op with active diagnostics, hover tooltip, and preedit
	allocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		ce.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent)
	})
	if allocs != 0 {
		t.Fatalf("CodeEditor.Draw with LSP overlays allocated %.2f times/run, expected 0", allocs)
	}

	// Verify TextInput preedit with 0 allocs/op when empty
	ti := NewTextInput("Name", 13)
	ti.Focused = true
	tiR := core.Rect{X: 0, Y: 0, W: 240, H: 36}
	tiIn := core.InputSnapshot{PreeditUTF8: "ab"}
	ti.Update(tiR, &tiIn)
	u.Reset(1.0)
	ti.Draw(u, core.ResolveTheme(nil), tiR, core.ResolveTheme(nil).Accent)
	if ti.CaretRect(tiR, 1.0).H <= 0 {
		t.Fatal("expected valid TextInput CaretRect")
	}
	tiIn.PreeditUTF8 = ""
	ti.Update(tiR, &tiIn)
	u.Reset(1.0)
	ti.Draw(u, core.ResolveTheme(nil), tiR, core.ResolveTheme(nil).Accent)
	tiAllocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		ti.Draw(u, core.ResolveTheme(nil), tiR, core.ResolveTheme(nil).Accent)
	})
	if tiAllocs != 0 {
		t.Fatalf("TextInput.Draw allocated %.2f times/run, expected 0", tiAllocs)
	}
}
