package widgets

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
)

func TestFocusManagerCycleAndActivate(t *testing.T) {
	var fm core.FocusManager
	ids := []string{"btn_a", "toggle_b", "slider_c", "input_d"}
	var in core.InputSnapshot

	// Frame 1: register order.
	fm.BeginFrame(&in, false)
	for _, id := range ids {
		fm.Register(id)
	}
	fm.EndFrame()

	// Frame 2: Tab focuses first control.
	in = core.InputSnapshot{KeyPressed: core.KeyTab}
	fm.BeginFrame(&in, false)
	if !fm.IsFocused("btn_a") {
		t.Fatalf("after first Tab expected btn_a focused, got %q (active=%v)", fm.CurrentID, fm.KeyNavActive)
	}
	for _, id := range ids {
		fm.Register(id)
	}
	fm.EndFrame()

	// Frame 3: Tab advances to toggle_b.
	in = core.InputSnapshot{KeyPressed: core.KeyTab}
	fm.BeginFrame(&in, false)
	if !fm.IsFocused("toggle_b") {
		t.Fatalf("after second Tab expected toggle_b focused, got %q", fm.CurrentID)
	}

	// Frame 4: Shift+Tab returns to btn_a.
	in = core.InputSnapshot{KeyPressed: core.KeyTab, Mods: core.ModShift}
	fm.BeginFrame(&in, false)
	if !fm.IsFocused("btn_a") {
		t.Fatalf("after Shift+Tab expected btn_a focused, got %q", fm.CurrentID)
	}

	in = core.InputSnapshot{KeyPressed: core.KeyEnter}
	if !fm.Activated("btn_a", &in) {
		t.Fatal("expected Enter to activate focused btn_a")
	}
	in = core.InputSnapshot{TextUTF8: " "}
	if !fm.Activated("btn_a", &in) {
		t.Fatal("expected Space to activate focused btn_a")
	}

	// Esc clears focus nav.
	in = core.InputSnapshot{KeyPressed: core.KeyEsc}
	fm.BeginFrame(&in, false)
	if fm.IsFocused("btn_a") {
		t.Fatal("expected Esc to clear focus")
	}
	fm.SetFocus("slider_c")
	if !fm.IsFocused("slider_c") {
		t.Fatal("expected SetFocus(slider_c) to activate focus")
	}
	fm.ClearFocus()
	if fm.IsFocused("slider_c") {
		t.Fatal("expected ClearFocus to remove focus")
	}
}

func TestWidgetsKeyboardNavigation(t *testing.T) {
	r := core.Rect{X: 0, Y: 0, W: 220, H: 32}

	// Checkbox: Enter and Space toggle when focused; ignored when unfocused.
	cb := &Checkbox{Label: "Enable"}
	var in core.InputSnapshot
	in.KeyPressed = core.KeyEnter
	if ch, _ := cb.UpdateFocused(r, &in, false); ch || cb.Checked {
		t.Fatal("unfocused checkbox should ignore Enter")
	}
	if ch, _ := cb.UpdateFocused(r, &in, true); !ch || !cb.Checked {
		t.Fatal("focused checkbox should toggle on Enter")
	}
	in.KeyPressed = 0
	in.TextUTF8 = " "
	if ch, _ := cb.UpdateFocused(r, &in, true); !ch || cb.Checked {
		t.Fatal("focused checkbox should toggle on Space")
	}

	// Toggle: Enter and Space toggle when focused.
	tg := NewToggle("VSync", false)
	in = core.InputSnapshot{KeyPressed: core.KeyEnter}
	if ch, _ := tg.UpdateFocused(r, &in, true); !ch || !tg.On {
		t.Fatal("focused toggle should turn on via Enter")
	}
	in = core.InputSnapshot{TextUTF8: " "}
	if ch, _ := tg.UpdateFocused(r, &in, true); !ch || tg.On {
		t.Fatal("focused toggle should turn off via Space")
	}

	// Slider: Left/Right/Shift+Right/Home/End.
	sl := &Slider{Label: "Scale", Min: 0, Max: 100, Value: 50}
	in = core.InputSnapshot{KeyPressed: core.KeyRight}
	if ch, _ := sl.UpdateFocused(r, &in, true); !ch || sl.Value != 55 {
		t.Fatalf("slider Right: got changed=%v val=%v, want 55", ch, sl.Value)
	}
	in = core.InputSnapshot{KeyPressed: core.KeyLeft, Mods: core.ModShift}
	if ch, _ := sl.UpdateFocused(r, &in, true); !ch || sl.Value != 45 {
		t.Fatalf("slider Shift+Left: got changed=%v val=%v, want 45", ch, sl.Value)
	}
	in = core.InputSnapshot{KeyPressed: core.KeyEnd}
	if ch, _ := sl.UpdateFocused(r, &in, true); !ch || sl.Value != 100 {
		t.Fatalf("slider End: got changed=%v val=%v, want 100", ch, sl.Value)
	}
	in = core.InputSnapshot{KeyPressed: core.KeyHome}
	if ch, _ := sl.UpdateFocused(r, &in, true); !ch || sl.Value != 0 {
		t.Fatalf("slider Home: got changed=%v val=%v, want 0", ch, sl.Value)
	}

	// Dropdown: Enter opens, Down moves hover, Enter selects and closes, Esc cancels.
	dd := NewDropdown("Backend", []string{"vk", "egl", "shm"}, 0)
	in = core.InputSnapshot{KeyPressed: core.KeyEnter}
	if _, _, consumed := dd.UpdateFocused(r, &in, true); !consumed || !dd.Open {
		t.Fatal("dropdown Enter should open menu when focused")
	}
	in = core.InputSnapshot{KeyPressed: core.KeyDown}
	dd.UpdateFocused(r, &in, true)
	if dd.HoverOpt != 1 {
		t.Fatalf("dropdown Down hoverOpt=%d, want 1", dd.HoverOpt)
	}
	in = core.InputSnapshot{KeyPressed: core.KeyEnter}
	if ch, _, _ := dd.UpdateFocused(r, &in, true); !ch || dd.Selected != 1 || dd.Open {
		t.Fatalf("dropdown Enter commit: ch=%v sel=%d open=%v", ch, dd.Selected, dd.Open)
	}
	in = core.InputSnapshot{TextUTF8: " "}
	dd.UpdateFocused(r, &in, true)
	if !dd.Open {
		t.Fatal("dropdown Space should reopen menu")
	}
	in = core.InputSnapshot{KeyPressed: core.KeyEsc}
	dd.UpdateFocused(r, &in, true)
	if dd.Open {
		t.Fatal("dropdown Esc should close menu")
	}

	// TreeView: SelectRelative + ExpandSelected + ToggleSelected.
	roots := []*TreeNode{
		{ID: "root", Label: "root", Expanded: false, Children: []*TreeNode{{ID: "child", Label: "child"}}},
		{ID: "leaf", Label: "leaf"},
	}
	tv := NewTreeView(roots)
	if !tv.SelectRelative(1, 200) || tv.SelectedID != "root" {
		t.Fatalf("tree first SelectRelative: got %q, want root", tv.SelectedID)
	}
	if !tv.ExpandSelected(true) || !roots[0].Expanded {
		t.Fatal("tree ExpandSelected(true) should expand root")
	}
	if !tv.SelectRelative(1, 200) || tv.SelectedID != "child" {
		t.Fatalf("tree SelectRelative(1): got %q, want child", tv.SelectedID)
	}
	tv.SelectRelative(-1, 200)
	if !tv.ToggleSelected() || roots[0].Expanded {
		t.Fatal("tree ToggleSelected should collapse root")
	}

	// DataTable: SelectRelative moves within visible rows.
	cols := []TableColumn{{Title: "Name", Width: 120}}
	rows := []TableRow{{ID: 1, Cells: []string{"a"}}, {ID: 2, Cells: []string{"b"}}, {ID: 3, Cells: []string{"c"}}}
	dt := NewDataTable(cols, rows)
	if !dt.SelectRelative(1, 140) || dt.SelectedID != 2 {
		t.Fatalf("datatable SelectRelative(1): got ID=%d, want 2", dt.SelectedID)
	}
	if !dt.SelectRelative(10, 140) || dt.SelectedID != 3 {
		t.Fatalf("datatable SelectRelative(10) clamp: got ID=%d, want 3", dt.SelectedID)
	}
}

func TestCyrillicClipboardRoundTrip(t *testing.T) {
	clipboard := ""
	clipSet := func(s string) { clipboard = s }
	clipGet := func() string { return clipboard }

	const sample = "Привіт, tiven! Їжак, єнот, ґанок."
	r := core.Rect{X: 0, Y: 0, W: 400, H: 36}

	// TextInput: Ctrl+A -> Ctrl+C -> Ctrl+X -> Ctrl+V.
	ti := NewTextInput("Пошук...", 13)
	ti.Focused = true
	ti.SetValue(sample)

	in := core.InputSnapshot{KeyPressed: 'A', Mods: core.ModCtrl, ClipboardSet: clipSet, ClipboardGet: clipGet}
	ti.Update(r, &in)
	in.KeyPressed = 'C'
	ti.Update(r, &in)
	if clipboard != sample {
		t.Fatalf("TextInput Ctrl+C got %q, want %q", clipboard, sample)
	}
	in.KeyPressed = 'X'
	ti.Update(r, &in)
	if ti.Value() != "" {
		t.Fatalf("TextInput Ctrl+X expected empty, got %q", ti.Value())
	}
	in.KeyPressed = 'V'
	ti.Update(r, &in)
	if ti.Value() != sample {
		t.Fatalf("TextInput Ctrl+V got %q, want %q", ti.Value(), sample)
	}

	// CodeEditor: Ctrl+A -> Ctrl+C -> Ctrl+X -> Ctrl+V -> Esc unfocus.
	clipboard = ""
	ce := NewCodeEditor("go", "const msg = \""+sample+"\"")
	ce.Focused = true
	er := core.Rect{X: 0, Y: 0, W: 500, H: 200}

	in = core.InputSnapshot{KeyPressed: 'A', Mods: core.ModCtrl, ClipboardSet: clipSet, ClipboardGet: clipGet}
	ce.Update(er, &in, 1.0)
	in.KeyPressed = 'C'
	ce.Update(er, &in, 1.0)
	expected := "const msg = \"" + sample + "\""
	if clipboard != expected {
		t.Fatalf("CodeEditor Ctrl+C got %q, want %q", clipboard, expected)
	}
	in.KeyPressed = 'X'
	ce.Update(er, &in, 1.0)
	if ce.Text() != "" {
		t.Fatalf("CodeEditor Ctrl+X expected empty, got %q", ce.Text())
	}
	in.KeyPressed = 'V'
	ce.Update(er, &in, 1.0)
	if ce.Text() != expected {
		t.Fatalf("CodeEditor Ctrl+V got %q, want %q", ce.Text(), expected)
	}
	in = core.InputSnapshot{KeyPressed: core.KeyEsc}
	ce.Update(er, &in, 1.0)
	if ce.Focused {
		t.Fatal("CodeEditor Esc should clear Focused")
	}
}
