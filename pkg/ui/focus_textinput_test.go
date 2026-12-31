package ui

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
	"github.com/VolodyaKraplych/tiven/pkg/widgets"
)

func newFocusTestContext() (*Context, *core.FocusManager, *core.InputSnapshot) {
	in := &core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0}
	fm := &core.FocusManager{}
	ctx := &Context{
		Builder:   render.NewUIBuilder(1.0),
		Input:     in,
		Theme:     core.ResolveTheme(nil),
		Focus:     fm,
		Width:     640,
		Height:    480,
		Scale:     1.0,
		deltaTime: 0.016,
	}
	return ctx, fm, in
}

func TestTabAndShiftTabActivateTextInputForTyping(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	ctx, fm, in := newFocusTestContext()
	fullName := NewTextInput("Full name", 13)
	username := NewTextInput("Username", 13)
	pw1 := NewPasswordInput("Password", 13)
	pw2 := NewPasswordInput("Password", 13) // identical placeholder tests unique focus IDs

	rFull := Rect{X: 20, Y: 20, W: 260, H: 36}
	rUser := Rect{X: 20, Y: 70, W: 260, H: 36}
	rPW1 := Rect{X: 20, Y: 120, W: 260, H: 36}
	rPW2 := Rect{X: 20, Y: 170, W: 260, H: 36}
	rBtn := Rect{X: 20, Y: 220, W: 140, H: 36}

	submitted := false
	stepFrame := func() {
		ctx.animating = false
		ctx.nextWakeMs = 0
		ctx.imeActive = false
		ctx.Builder.Reset(1.0)
		fm.BeginFrame(in, false)
		ctx.TextInput(rFull, fullName)
		ctx.TextInput(rUser, username)
		ctx.TextInput(rPW1, pw1)
		ctx.TextInput(rPW2, pw2)
		if ctx.PrimaryButton(rBtn, "Submit") {
			submitted = true
		}
		fm.EndFrame()
	}

	// Frame 1: register focus order.
	stepFrame()
	if fullName.Focused || username.Focused || pw1.Focused || pw2.Focused {
		t.Fatal("expected all inputs unfocused initially")
	}

	// Tab onto fullName (simulate backend sending TextUTF8="\t" alongside KeyTab).
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab, TextUTF8: "\t"}
	stepFrame()
	if !fullName.Focused || !fm.IsFocused(fullName.FocusID()) {
		t.Fatal("expected Tab to activate fullName immediately")
	}
	if !ctx.imeActive || ctx.nextWakeMs < 16 || ctx.nextWakeMs > 530 {
		t.Fatalf("expected active IME and valid blink wake after Tab, got ime=%v wake=%d", ctx.imeActive, ctx.nextWakeMs)
	}
	if fullName.Value() != "" {
		t.Fatalf("Tab must not insert whitespace into fullName, got %q", fullName.Value())
	}

	// Type and backspace without any mouse click.
	for _, s := range []string{"A", "l", "i", "c", "e", "X"} {
		*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: s}
		stepFrame()
	}
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: core.KeyBackspace}
	stepFrame()
	if fullName.Value() != "Alice" {
		t.Fatalf("fullName value = %q, want %q", fullName.Value(), "Alice")
	}

	// Tab to username.
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab, TextUTF8: "\t"}
	stepFrame()
	if fullName.Focused || !username.Focused {
		t.Fatalf("expected focus moved to username, got fullName=%v username=%v", fullName.Focused, username.Focused)
	}
	if fullName.Value() != "Alice" {
		t.Fatalf("Tab out must not alter fullName, got %q", fullName.Value())
	}
	for _, s := range []string{"a", "l", "x"} {
		*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: s}
		stepFrame()
	}
	if username.Value() != "alx" {
		t.Fatalf("username value = %q, want %q", username.Value(), "alx")
	}

	// Tab to first password field, type, then Tab to second password field with same placeholder.
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab}
	stepFrame()
	if username.Focused || !pw1.Focused || pw2.Focused {
		t.Fatalf("expected pw1 focused, got user=%v pw1=%v pw2=%v", username.Focused, pw1.Focused, pw2.Focused)
	}
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: "s"}
	stepFrame()
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: "1"}
	stepFrame()

	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab}
	stepFrame()
	if pw1.Focused || !pw2.Focused {
		t.Fatalf("expected pw2 focused (unique ID despite same placeholder), got pw1=%v pw2=%v", pw1.Focused, pw2.Focused)
	}
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: "s"}
	stepFrame()
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: "2"}
	stepFrame()
	if pw1.Value() != "s1" || pw2.Value() != "s2" {
		t.Fatalf("password values mismatch: pw1=%q pw2=%q", pw1.Value(), pw2.Value())
	}

	// Tab off pw2 onto Submit button and activate with Enter.
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab}
	stepFrame()
	if pw2.Focused || !fm.IsFocused("Submit") {
		t.Fatalf("expected Submit button focused, got pw2=%v cur=%q", pw2.Focused, fm.CurrentID)
	}
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: core.KeyEnter}
	stepFrame()
	if !submitted {
		t.Fatal("expected Enter on Submit button to submit")
	}

	// Shift+Tab back to pw2, then pw1, then username, then fullName (caret at end of existing text).
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab, Mods: core.ModShift}
	stepFrame()
	if !pw2.Focused || pw2.Cursor != len(pw2.Runes) {
		t.Fatalf("expected pw2 focused with caret at end, got focused=%v cursor=%d len=%d", pw2.Focused, pw2.Cursor, len(pw2.Runes))
	}
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: core.KeyBackspace}
	stepFrame()
	if pw2.Value() != "s" {
		t.Fatalf("Shift+Tab + Backspace on pw2 = %q, want %q", pw2.Value(), "s")
	}
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab, Mods: core.ModShift}
	stepFrame()
	if !pw1.Focused || pw2.Focused {
		t.Fatalf("expected Shift+Tab onto pw1, got pw1=%v pw2=%v", pw1.Focused, pw2.Focused)
	}
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab, Mods: core.ModShift}
	stepFrame()
	if !username.Focused || pw1.Focused || username.Cursor != 3 {
		t.Fatalf("expected Shift+Tab onto username at end, got focused=%v cursor=%d", username.Focused, username.Cursor)
	}
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: "!"}
	stepFrame()
	if username.Value() != "alx!" {
		t.Fatalf("username after Shift+Tab append = %q, want %q", username.Value(), "alx!")
	}
}

func TestTabAfterMouseClickAdvancesFromClickedTextInput(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	ctx, fm, in := newFocusTestContext()
	f1 := NewTextInput("First", 13)
	f2 := NewTextInput("Second", 13)
	f3 := NewTextInput("Third", 13)
	r1 := Rect{X: 20, Y: 20, W: 240, H: 36}
	r2 := Rect{X: 20, Y: 70, W: 240, H: 36}
	r3 := Rect{X: 20, Y: 120, W: 240, H: 36}

	stepFrame := func() {
		ctx.Builder.Reset(1.0)
		fm.BeginFrame(in, false)
		ctx.TextInput(r1, f1)
		ctx.TextInput(r2, f2)
		ctx.TextInput(r3, f3)
		fm.EndFrame()
	}

	stepFrame()

	// Click directly on the second field.
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, MouseX: 40, MouseY: 88, MouseDown: true, PrevDown: false, Clicked: true}
	stepFrame()
	if !f2.Focused || f1.Focused || f3.Focused {
		t.Fatalf("expected f2 focused after click, got f1=%v f2=%v f3=%v", f1.Focused, f2.Focused, f3.Focused)
	}
	if fm.KeyNavActive {
		t.Fatal("mouse click must not enable keyboard focus ring")
	}

	// Release mouse and press Tab: should move to f3, not wrap back to f1.
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab}
	stepFrame()
	if !f3.Focused || f2.Focused || f1.Focused {
		t.Fatalf("expected Tab after clicking f2 to focus f3, got f1=%v f2=%v f3=%v", f1.Focused, f2.Focused, f3.Focused)
	}
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: "z"}
	stepFrame()
	if f3.Value() != "z" {
		t.Fatalf("expected immediate typing into f3, got %q", f3.Value())
	}
}

func TestTabActivatesZeroValueTextInputAndTextArea(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	ctx, fm, in := newFocusTestContext()
	ti := &TextInput{} // empty placeholder, zero blinkEpoch
	ta := widgets.NewTextArea("Notes", 13)
	r1 := Rect{X: 20, Y: 20, W: 240, H: 36}
	r2 := Rect{X: 20, Y: 70, W: 240, H: 100}

	stepFrame := func() {
		ctx.nextWakeMs = 0
		ctx.imeActive = false
		ctx.Builder.Reset(1.0)
		fm.BeginFrame(in, false)
		ctx.TextInput(r1, ti)
		ctx.TextArea(r2, ta)
		fm.EndFrame()
	}

	stepFrame()
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab, TextUTF8: "\t"}
	stepFrame()
	if !ti.Focused || ti.Cursor != 0 || ctx.nextWakeMs < 16 || ctx.nextWakeMs > 530 {
		t.Fatalf("unexpected zero-value TextInput state: focused=%v cursor=%d wake=%d", ti.Focused, ti.Cursor, ctx.nextWakeMs)
	}
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: "o"}
	stepFrame()
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: "k"}
	stepFrame()
	if ti.Value() != "ok" {
		t.Fatalf("zero-value TextInput got %q, want %q", ti.Value(), "ok")
	}

	// Tab into TextArea and type without inserting tab spaces.
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab, TextUTF8: "\t"}
	stepFrame()
	if ti.Focused || !ta.Focused || !ctx.imeActive || ctx.nextWakeMs < 16 || ctx.nextWakeMs > 530 {
		t.Fatalf("expected TextArea focused with IME and blink wake, got ti=%v ta=%v ime=%v wake=%d", ti.Focused, ta.Focused, ctx.imeActive, ctx.nextWakeMs)
	}
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: "h"}
	stepFrame()
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, TextUTF8: "i"}
	stepFrame()
	if ta.Value() != "hi" {
		t.Fatalf("TextArea value = %q, want %q", ta.Value(), "hi")
	}
	// Tab back out of TextArea.
	*in = core.InputSnapshot{Width: 640, Height: 480, Scale: 1.0, KeyPressed: KeyTab, TextUTF8: "\t"}
	stepFrame()
	if ta.Focused || !ti.Focused || ta.Value() != "hi" {
		t.Fatalf("expected Tab out of TextArea back to ti, got ti=%v ta=%v taVal=%q", ti.Focused, ta.Focused, ta.Value())
	}
}
