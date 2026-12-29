package widgets

import (
	"fmt"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestTextInputBlurClearsSelection(t *testing.T) {
	rA := core.Rect{X: 10, Y: 10, W: 200, H: 36}
	rB := core.Rect{X: 10, Y: 60, W: 200, H: 36}

	setup := func() (*TextInput, *TextInput) {
		a := NewTextInput("Username", 13)
		a.SetValue("alice")
		a.Focused = true
		a.SelAnchor = 0
		a.Cursor = len(a.Runes)

		b := NewTextInput("Full name", 13)
		b.SetValue("Alice")
		return a, b
	}

	// Normal JustPressed click in field B blurs field A and clears selection.
	a, b := setup()
	in := &core.InputSnapshot{MouseX: 20, MouseY: 70, MouseDown: true, PrevDown: false, Scale: 1.0}
	a.Update(rA, in)
	b.Update(rB, in)
	if a.Focused || a.SelAnchor != a.Cursor {
		t.Fatalf("expected field A blurred with cleared selection, got focused=%v anchor=%d cursor=%d", a.Focused, a.SelAnchor, a.Cursor)
	}
	if !b.Focused {
		t.Fatalf("expected field B focused after JustPressed")
	}

	// Fast single-frame click (Clicked=true, MouseDown=false, PrevDown=false).
	a, b = setup()
	inFast := &core.InputSnapshot{MouseX: 20, MouseY: 70, Clicked: true, MouseDown: false, PrevDown: false, Scale: 1.0}
	a.Update(rA, inFast)
	b.Update(rB, inFast)
	if a.Focused || a.SelAnchor != a.Cursor {
		t.Fatalf("expected field A blurred with cleared selection on fast click, got focused=%v anchor=%d cursor=%d", a.Focused, a.SelAnchor, a.Cursor)
	}
	if !b.Focused || b.dragging {
		t.Fatalf("expected field B focused without dragging on fast click, got focused=%v dragging=%v", b.Focused, b.dragging)
	}

	// External blur (Focused = false) clears selection on next Update.
	a, _ = setup()
	a.Focused = false
	_, redraw := a.Update(rA, &core.InputSnapshot{Scale: 1.0})
	if a.SelAnchor != a.Cursor || !redraw {
		t.Fatalf("expected external blur to clear selection and request redraw, got anchor=%d cursor=%d redraw=%v", a.SelAnchor, a.Cursor, redraw)
	}

	// Esc clears focus and selection.
	a, _ = setup()
	a.Update(rA, &core.InputSnapshot{KeyPressed: core.KeyEsc, Scale: 1.0})
	if a.Focused || a.SelAnchor != a.Cursor {
		t.Fatalf("expected Esc to blur and clear selection, got focused=%v anchor=%d cursor=%d", a.Focused, a.SelAnchor, a.Cursor)
	}
}

func typeRunesIntoTextInput(ti *TextInput, r core.Rect, s string) {
	for _, rn := range s {
		in := core.InputSnapshot{TextUTF8: string(rn), Scale: 1.0}
		ti.Update(r, &in)
	}
}

func typeRunesIntoTextArea(ta *TextArea, r core.Rect, s string) {
	for _, rn := range s {
		var in core.InputSnapshot
		if rn == '\n' {
			in = core.InputSnapshot{KeyPressed: core.KeyEnter, Scale: 1.0}
		} else {
			in = core.InputSnapshot{TextUTF8: string(rn), Scale: 1.0}
		}
		ta.Update(r, &in)
	}
}

func assertTextInputBounds(t *testing.T, ti *TextInput) {
	t.Helper()
	n := len(ti.Runes)
	if ti.Cursor < 0 || ti.Cursor > n {
		t.Fatalf("TextInput Cursor out of bounds: %d not in [0,%d] (text=%q)", ti.Cursor, n, ti.Value())
	}
	if ti.SelAnchor < 0 || ti.SelAnchor > n {
		t.Fatalf("TextInput SelAnchor out of bounds: %d not in [0,%d] (text=%q)", ti.SelAnchor, n, ti.Value())
	}
}

func assertTextAreaBounds(t *testing.T, ta *TextArea) {
	t.Helper()
	n := len(ta.Runes)
	if ta.Cursor < 0 || ta.Cursor > n {
		t.Fatalf("TextArea Cursor out of bounds: %d not in [0,%d] (text=%q)", ta.Cursor, n, ta.Value())
	}
	if ta.SelAnchor < 0 || ta.SelAnchor > n {
		t.Fatalf("TextArea SelAnchor out of bounds: %d not in [0,%d] (text=%q)", ta.SelAnchor, n, ta.Value())
	}
}

func TestTextInputUndoRedoTypingAndCoalescing(t *testing.T) {
	r := core.Rect{X: 0, Y: 0, W: 260, H: 36}
	ti := NewTextInput("Input", 13)
	ti.Focused = true

	typeRunesIntoTextInput(ti, r, "hello world")
	if ti.Value() != "hello world" {
		t.Fatalf("got %q, want %q", ti.Value(), "hello world")
	}

	// Ctrl+Alt+Z must NOT trigger Undo.
	changed, _ := ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl | core.ModAlt, Scale: 1.0})
	if changed || ti.Value() != "hello world" {
		t.Fatalf("Ctrl+Alt+Z unexpectedly modified text: changed=%v value=%q", changed, ti.Value())
	}

	// First Ctrl+Z undoes " world" -> "hello".
	changed, redraw := ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if !changed || !redraw || ti.Value() != "hello" {
		t.Fatalf("after 1st Ctrl+Z: changed=%v redraw=%v value=%q", changed, redraw, ti.Value())
	}
	assertTextInputBounds(t, ti)

	// Second Ctrl+Z undoes "hello" -> "".
	changed, redraw = ti.Update(r, &core.InputSnapshot{KeyPressed: 'Z', Mods: core.ModCtrl, Scale: 1.0})
	if !changed || !redraw || ti.Value() != "" {
		t.Fatalf("after 2nd Ctrl+Z: changed=%v redraw=%v value=%q", changed, redraw, ti.Value())
	}

	// Third Ctrl+Z is a no-op.
	changed, redraw = ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if changed || redraw || ti.Value() != "" {
		t.Fatalf("after 3rd Ctrl+Z: expected no-op, got changed=%v redraw=%v value=%q", changed, redraw, ti.Value())
	}

	// Ctrl+Shift+Z redoes -> "hello".
	changed, redraw = ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl | core.ModShift, Scale: 1.0})
	if !changed || !redraw || ti.Value() != "hello" {
		t.Fatalf("after Ctrl+Shift+Z: changed=%v redraw=%v value=%q", changed, redraw, ti.Value())
	}

	// Ctrl+Y redoes -> "hello world".
	changed, redraw = ti.Update(r, &core.InputSnapshot{KeyPressed: 'y', Mods: core.ModCtrl, Scale: 1.0})
	if !changed || !redraw || ti.Value() != "hello world" {
		t.Fatalf("after Ctrl+Y: changed=%v redraw=%v value=%q", changed, redraw, ti.Value())
	}

	// macOS Cmd+Z / Cmd+Shift+Z / Cmd+Y parity.
	changed, _ = ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModSuper, Scale: 1.0})
	if !changed || ti.Value() != "hello" {
		t.Fatalf("after Cmd+Z: changed=%v value=%q", changed, ti.Value())
	}
	changed, _ = ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModSuper | core.ModShift, Scale: 1.0})
	if !changed || ti.Value() != "hello world" {
		t.Fatalf("after Cmd+Shift+Z: changed=%v value=%q", changed, ti.Value())
	}
	changed, _ = ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModSuper, Scale: 1.0})
	if !changed || ti.Value() != "hello" {
		t.Fatalf("after 2nd Cmd+Z: changed=%v value=%q", changed, ti.Value())
	}
	changed, _ = ti.Update(r, &core.InputSnapshot{KeyPressed: 'y', Mods: core.ModSuper, Scale: 1.0})
	if !changed || ti.Value() != "hello world" {
		t.Fatalf("after Cmd+Y: changed=%v value=%q", changed, ti.Value())
	}
}

func TestTextInputUndoRedoClearRedoOnNewInput(t *testing.T) {
	r := core.Rect{X: 0, Y: 0, W: 260, H: 36}
	ti := NewTextInput("Input", 13)
	ti.Focused = true

	typeRunesIntoTextInput(ti, r, "alpha beta")
	ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if ti.Value() != "alpha" || !ti.CanRedo() {
		t.Fatalf("expected 'alpha' with redo available, got %q canRedo=%v", ti.Value(), ti.CanRedo())
	}

	typeRunesIntoTextInput(ti, r, " gamma")
	if ti.CanRedo() {
		t.Fatal("expected redo cleared after new input")
	}

	changed, _ := ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl | core.ModShift, Scale: 1.0})
	if changed {
		t.Fatal("Ctrl+Shift+Z should be a no-op after redo branch was cleared")
	}
	changed, _ = ti.Update(r, &core.InputSnapshot{KeyPressed: 'y', Mods: core.ModCtrl, Scale: 1.0})
	if changed {
		t.Fatal("Ctrl+Y should be a no-op after redo branch was cleared")
	}

	ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if ti.Value() != "alpha" {
		t.Fatalf("expected Undo to revert new input to 'alpha', got %q", ti.Value())
	}
}

func TestTextInputUndoRedoPasteCutAndSelectionReplace(t *testing.T) {
	r := core.Rect{X: 0, Y: 0, W: 260, H: 36}
	ti := NewTextInput("Input", 13)
	ti.Focused = true
	ti.SetValue("abcdef")
	clip := "XYZ"

	// Paste at end.
	ti.Update(r, &core.InputSnapshot{
		KeyPressed:   'v',
		Mods:         core.ModCtrl,
		ClipboardGet: func() string { return clip },
		Scale:        1.0,
	})
	if ti.Value() != "abcdefXYZ" {
		t.Fatalf("after paste got %q", ti.Value())
	}
	ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if ti.Value() != "abcdef" || ti.Cursor != 6 {
		t.Fatalf("after undo paste got %q cursor=%d", ti.Value(), ti.Cursor)
	}

	// Empty paste and no-op Delete at end must NOT clear redo.
	ti.Update(r, &core.InputSnapshot{
		KeyPressed:   'v',
		Mods:         core.ModCtrl,
		ClipboardGet: func() string { return "" },
		Scale:        1.0,
	})
	ti.Update(r, &core.InputSnapshot{KeyPressed: core.KeyDelete, Scale: 1.0})
	if !ti.CanRedo() {
		t.Fatal("no-op paste/delete unexpectedly cleared redo")
	}

	// Redo paste.
	ti.Update(r, &core.InputSnapshot{KeyPressed: 'y', Mods: core.ModCtrl, Scale: 1.0})
	if ti.Value() != "abcdefXYZ" {
		t.Fatalf("after redo paste got %q", ti.Value())
	}

	// Cut selection -> Undo restores both text and selection.
	ti.SelAnchor = 1
	ti.Cursor = 4
	var cut string
	ti.Update(r, &core.InputSnapshot{
		KeyPressed:   'x',
		Mods:         core.ModCtrl,
		ClipboardSet: func(s string) { cut = s },
		Scale:        1.0,
	})
	if cut != "bcd" || ti.Value() != "aefXYZ" {
		t.Fatalf("after cut got cut=%q value=%q", cut, ti.Value())
	}
	ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if ti.Value() != "abcdefXYZ" || ti.SelAnchor != 1 || ti.Cursor != 4 {
		t.Fatalf("after undo cut got value=%q selAnchor=%d cursor=%d", ti.Value(), ti.SelAnchor, ti.Cursor)
	}

	// Typing over a selection -> Undo restores original text and selection.
	ti.Update(r, &core.InputSnapshot{TextUTF8: "Q", Scale: 1.0})
	if ti.Value() != "aQefXYZ" {
		t.Fatalf("after replacing selection got %q", ti.Value())
	}
	ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if ti.Value() != "abcdefXYZ" || ti.SelAnchor != 1 || ti.Cursor != 4 {
		t.Fatalf("after undo selection replace got value=%q selAnchor=%d cursor=%d", ti.Value(), ti.SelAnchor, ti.Cursor)
	}

	// Cut full text without selection -> Undo restores full text.
	ti.SelAnchor = ti.Cursor
	ti.Update(r, &core.InputSnapshot{
		KeyPressed:   'x',
		Mods:         core.ModCtrl,
		ClipboardSet: func(s string) { cut = s },
		Scale:        1.0,
	})
	if cut != "abcdefXYZ" || ti.Value() != "" {
		t.Fatalf("after full cut got cut=%q value=%q", cut, ti.Value())
	}
	ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if ti.Value() != "abcdefXYZ" {
		t.Fatalf("after undo full cut got %q", ti.Value())
	}

	// No-op Backspace at index 0 must NOT push an undo snapshot or clear redo.
	ti.SetValue("hi")
	ti.Cursor = 0
	ti.SelAnchor = 0
	ti.Update(r, &core.InputSnapshot{KeyPressed: core.KeyBackspace, Scale: 1.0})
	if ti.CanUndo() {
		t.Fatal("no-op backspace at index 0 pushed an undo snapshot")
	}
}

func TestTextInputUndoRedoUTF8Cyrillic(t *testing.T) {
	r := core.Rect{X: 0, Y: 0, W: 320, H: 36}
	ti := NewTextInput("Поле", 13)
	ti.Focused = true

	typeRunesIntoTextInput(ti, r, "Привіт світ")
	assertTextInputBounds(t, ti)
	if ti.Value() != "Привіт світ" {
		t.Fatalf("got %q", ti.Value())
	}

	ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	assertTextInputBounds(t, ti)
	if ti.Value() != "Привіт" {
		t.Fatalf("after 1st undo got %q, want %q", ti.Value(), "Привіт")
	}

	// Paste Cyrillic phrase with special Ukrainian letters.
	ti.Update(r, &core.InputSnapshot{
		KeyPressed:   'v',
		Mods:         core.ModCtrl,
		ClipboardGet: func() string { return " — Їжак і ґава" },
		Scale:        1.0,
	})
	assertTextInputBounds(t, ti)
	if ti.Value() != "Привіт — Їжак і ґава" {
		t.Fatalf("after paste got %q", ti.Value())
	}

	// Cut word "Їжак" using rune indices (9..13).
	ti.SelAnchor = 9
	ti.Cursor = 13
	var cut string
	ti.Update(r, &core.InputSnapshot{
		KeyPressed:   'x',
		Mods:         core.ModCtrl,
		ClipboardSet: func(s string) { cut = s },
		Scale:        1.0,
	})
	assertTextInputBounds(t, ti)
	if cut != "Їжак" || ti.Value() != "Привіт —  і ґава" {
		t.Fatalf("after cyrillic cut got cut=%q value=%q", cut, ti.Value())
	}

	ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	assertTextInputBounds(t, ti)
	if ti.Value() != "Привіт — Їжак і ґава" || ti.SelAnchor != 9 || ti.Cursor != 13 {
		t.Fatalf("after undo cyrillic cut got value=%q sel=%d..%d", ti.Value(), ti.SelAnchor, ti.Cursor)
	}

	// Replace entire text with "Єдність" and undo back.
	ti.SelAnchor = 0
	ti.Cursor = len(ti.Runes)
	ti.Update(r, &core.InputSnapshot{TextUTF8: "Єдність", Scale: 1.0})
	assertTextInputBounds(t, ti)
	if ti.Value() != "Єдність" {
		t.Fatalf("got %q", ti.Value())
	}
	ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	assertTextInputBounds(t, ti)
	if ti.Value() != "Привіт — Їжак і ґава" {
		t.Fatalf("after undo got %q", ti.Value())
	}
}

func TestTextInputUndoStackLimit(t *testing.T) {
	r := core.Rect{X: 0, Y: 0, W: 300, H: 36}
	ti := NewTextInput("Limit", 13)
	ti.Focused = true

	total := textUndoMaxEntries + 25
	for i := 1; i <= total; i++ {
		tok := fmt.Sprintf("p%d,", i)
		ti.Update(r, &core.InputSnapshot{
			KeyPressed:   'v',
			Mods:         core.ModCtrl,
			ClipboardGet: func() string { return tok },
			Scale:        1.0,
		})
	}
	latest := ti.Value()

	undone := 0
	for {
		changed, _ := ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
		if !changed {
			break
		}
		undone++
	}
	if undone != textUndoMaxEntries {
		t.Fatalf("expected exactly %d undos, got %d", textUndoMaxEntries, undone)
	}

	redone := 0
	for {
		changed, _ := ti.Update(r, &core.InputSnapshot{KeyPressed: 'y', Mods: core.ModCtrl, Scale: 1.0})
		if !changed {
			break
		}
		redone++
	}
	if redone != textUndoMaxEntries {
		t.Fatalf("expected exactly %d redos, got %d", textUndoMaxEntries, redone)
	}
	if ti.Value() != latest {
		t.Fatalf("expected latest value restored after full redo")
	}
}

func TestTextInputPasswordNoUndoHistory(t *testing.T) {
	r := core.Rect{X: 0, Y: 0, W: 260, H: 36}
	ti := NewTextInput("Password", 13)
	ti.Password = true
	ti.Focused = true

	for _, show := range []bool{false, true} {
		ti.ShowPassword = show
		ti.SetValue("")
		typeRunesIntoTextInput(ti, r, "secret123")
		ti.Update(r, &core.InputSnapshot{
			KeyPressed:   'v',
			Mods:         core.ModCtrl,
			ClipboardGet: func() string { return "!" },
			Scale:        1.0,
		})
		ti.Update(r, &core.InputSnapshot{KeyPressed: core.KeyBackspace, Scale: 1.0})
		ti.SelAnchor = 0
		ti.Cursor = 3
		ti.Update(r, &core.InputSnapshot{
			KeyPressed:   'x',
			Mods:         core.ModCtrl,
			ClipboardSet: func(string) {},
			Scale:        1.0,
		})
		if ti.CanUndo() || ti.CanRedo() {
			t.Fatalf("password field stored history (show=%v): canUndo=%v canRedo=%v", show, ti.CanUndo(), ti.CanRedo())
		}
		before := ti.Value()
		if changed, _ := ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0}); changed || ti.Value() != before {
			t.Fatalf("Ctrl+Z modified password field (show=%v)", show)
		}
		if changed, _ := ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl | core.ModShift, Scale: 1.0}); changed {
			t.Fatalf("Ctrl+Shift+Z modified password field (show=%v)", show)
		}
		if changed, _ := ti.Update(r, &core.InputSnapshot{KeyPressed: 'y', Mods: core.ModCtrl, Scale: 1.0}); changed {
			t.Fatalf("Ctrl+Y modified password field (show=%v)", show)
		}
	}

	// Switching an existing field to Password mode clears prior history.
	plain := NewTextInput("Field", 13)
	plain.Focused = true
	typeRunesIntoTextInput(plain, r, "public")
	if !plain.CanUndo() {
		t.Fatal("expected plain field to have undo history")
	}
	plain.Password = true
	if plain.CanUndo() || plain.CanRedo() {
		t.Fatal("expected switching to Password=true to clear history")
	}
	if changed, _ := plain.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0}); changed || plain.Value() != "public" {
		t.Fatalf("Ctrl+Z restored history after switching to Password=true: changed=%v value=%q", changed, plain.Value())
	}
}

func TestTextInputExternalMutationAndSetValue(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	r := core.Rect{X: 0, Y: 0, W: 260, H: 36}
	u := render.NewUIBuilder(1.0)
	ti := NewTextInput("Input", 13)
	ti.Focused = true

	typeRunesIntoTextInput(ti, r, "first")
	if !ti.CanUndo() {
		t.Fatal("expected undo history before SetValue")
	}
	ti.SetValue("reset")
	if ti.CanUndo() || ti.CanRedo() {
		t.Fatal("expected SetValue to clear undo/redo history")
	}

	// Shorten Runes directly while Cursor/SelAnchor point past the new end.
	ti.Runes = []rune("hi")
	ti.Cursor = 99
	ti.SelAnchor = 50
	ti.Update(r, &core.InputSnapshot{Scale: 1.0})
	assertTextInputBounds(t, ti)

	ti.Cursor = 99
	ti.SelAnchor = -5
	u.Reset(1.0)
	ti.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8)
	assertTextInputBounds(t, ti)

	// External mutation must break typing coalescing.
	ti.SetValue("")
	typeRunesIntoTextInput(ti, r, "abc")
	ti.Runes = []rune("ext")
	ti.Cursor = len(ti.Runes)
	ti.SelAnchor = ti.Cursor
	ti.Update(r, &core.InputSnapshot{TextUTF8: "!", Scale: 1.0})
	if ti.Value() != "ext!" {
		t.Fatalf("got %q", ti.Value())
	}
	ti.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if ti.Value() != "ext" {
		t.Fatalf("expected Undo to preserve externally mutated value 'ext', got %q", ti.Value())
	}
}

func TestTextInputDrawZeroAllocWithHistory(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	r := core.Rect{X: 0, Y: 0, W: 260, H: 36}
	ti := NewTextInput("Input", 13)
	ti.Focused = true
	typeRunesIntoTextInput(ti, r, "hello world")
	ti.Focused = false

	u := render.NewUIBuilder(1.0)
	th := core.ResolveTheme(nil)
	in := &core.InputSnapshot{Scale: 1.0}

	// Warm up display cache and builder buffer.
	u.Reset(1.0)
	ti.Update(r, in)
	ti.Draw(u, th, r, 0xFF38BDF8)

	drawAllocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		ti.Draw(u, th, r, 0xFF38BDF8)
	})
	if drawAllocs != 0 {
		t.Fatalf("unfocused TextInput.Draw allocated %.2f times/run, expected 0", drawAllocs)
	}

	updateAllocs := testing.AllocsPerRun(200, func() {
		ti.Update(r, in)
	})
	if updateAllocs != 0 {
		t.Fatalf("idle TextInput.Update allocated %.2f times/run, expected 0", updateAllocs)
	}
}

func TestTextAreaUndoRedo(t *testing.T) {
	r := core.Rect{X: 0, Y: 0, W: 360, H: 180}
	ta := NewTextArea("Notes", 13)
	ta.Focused = true

	typeRunesIntoTextArea(ta, r, "Привіт\nсвіт")
	assertTextAreaBounds(t, ta)
	if ta.Value() != "Привіт\nсвіт" {
		t.Fatalf("got %q", ta.Value())
	}

	// Undo "світ", then "\n", then "Привіт".
	ta.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if ta.Value() != "Привіт\n" {
		t.Fatalf("after 1st undo got %q", ta.Value())
	}
	ta.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModSuper, Scale: 1.0})
	if ta.Value() != "Привіт" {
		t.Fatalf("after 2nd undo (Cmd+Z) got %q", ta.Value())
	}

	// Redo via Ctrl+Shift+Z and Cmd+Shift+Z.
	ta.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl | core.ModShift, Scale: 1.0})
	if ta.Value() != "Привіт\n" {
		t.Fatalf("after Ctrl+Shift+Z got %q", ta.Value())
	}
	ta.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModSuper | core.ModShift, Scale: 1.0})
	if ta.Value() != "Привіт\nсвіт" {
		t.Fatalf("after Cmd+Shift+Z got %q", ta.Value())
	}

	// Undo then type new text clears redo.
	ta.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	ta.Update(r, &core.InputSnapshot{TextUTF8: "!", Scale: 1.0})
	if ta.CanRedo() {
		t.Fatal("expected redo cleared after new input in TextArea")
	}

	// Paste + Undo + Redo via Ctrl+Y.
	ta.Update(r, &core.InputSnapshot{
		KeyPressed:   'v',
		Mods:         core.ModCtrl,
		ClipboardGet: func() string { return "\nЇжак" },
		Scale:        1.0,
	})
	if ta.Value() != "Привіт\n!\nЇжак" {
		t.Fatalf("after paste got %q", ta.Value())
	}
	ta.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if ta.Value() != "Привіт\n!" {
		t.Fatalf("after undo paste got %q", ta.Value())
	}
	ta.Update(r, &core.InputSnapshot{KeyPressed: 'y', Mods: core.ModCtrl, Scale: 1.0})
	if ta.Value() != "Привіт\n!\nЇжак" {
		t.Fatalf("after Ctrl+Y paste got %q", ta.Value())
	}

	// Cut selection + Undo restores selection.
	ta.SelAnchor = 0
	ta.Cursor = 6
	var cut string
	ta.Update(r, &core.InputSnapshot{
		KeyPressed:   'x',
		Mods:         core.ModCtrl,
		ClipboardSet: func(s string) { cut = s },
		Scale:        1.0,
	})
	if cut != "Привіт" || ta.Value() != "\n!\nЇжак" {
		t.Fatalf("after cut got cut=%q value=%q", cut, ta.Value())
	}
	ta.Update(r, &core.InputSnapshot{KeyPressed: 'z', Mods: core.ModCtrl, Scale: 1.0})
	if ta.Value() != "Привіт\n!\nЇжак" || ta.SelAnchor != 0 || ta.Cursor != 6 {
		t.Fatalf("after undo cut got value=%q sel=%d..%d", ta.Value(), ta.SelAnchor, ta.Cursor)
	}

	// SetValue clears history and external shortening clamps safely.
	ta.SetValue("reset")
	if ta.CanUndo() || ta.CanRedo() {
		t.Fatal("expected SetValue to clear TextArea history")
	}
	ta.Runes = []rune("x")
	ta.Cursor = 50
	ta.SelAnchor = 40
	ta.Update(r, &core.InputSnapshot{Scale: 1.0})
	assertTextAreaBounds(t, ta)

	// Stack limit.
	for i := 1; i <= textUndoMaxEntries+20; i++ {
		tok := fmt.Sprintf("l%d\n", i)
		ta.Update(r, &core.InputSnapshot{
			KeyPressed:   'v',
			Mods:         core.ModCtrl,
			ClipboardGet: func() string { return tok },
			Scale:        1.0,
		})
	}
	undone := 0
	for ta.Undo() {
		undone++
	}
	if undone != textUndoMaxEntries {
		t.Fatalf("expected %d undos in TextArea, got %d", textUndoMaxEntries, undone)
	}
}
