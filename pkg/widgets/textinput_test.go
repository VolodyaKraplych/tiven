package widgets

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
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
