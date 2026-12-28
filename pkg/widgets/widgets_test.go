package widgets

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestTextInput(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	ti := NewTextInput("Placeholder", 13)
	ti.SetValue("Привіт")
	if ti.Value() != "Привіт" {
		t.Fatalf("expected 'Привіт', got %q", ti.Value())
	}
	// Verify SetValue invalidates cachedDisp
	u := render.NewUIBuilder(1.0)
	r := core.Rect{X: 10, Y: 10, W: 240, H: 36}
	ti.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8)
	ti.SetValue("Оновлено")
	if ti.displayString() != "Оновлено" {
		t.Fatalf("stale displayString after SetValue: %q", ti.displayString())
	}

	// Focus + type + backspace
	ti.Focused = true
	var in core.InputSnapshot
	in.TextUTF8 = "!"
	ti.Update(r, &in)
	if ti.Value() != "Оновлено!" {
		t.Fatalf("expected 'Оновлено!', got %q", ti.Value())
	}
	in = core.InputSnapshot{KeyPressed: core.KeyBackspace}
	ti.Update(r, &in)
	if ti.Value() != "Оновлено" {
		t.Fatalf("expected 'Оновлено' after backspace, got %q", ti.Value())
	}
}

func TestCodeEditorEditUndoAndZeroAlloc(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	ce := NewCodeEditor("go", "package main\nfunc main() {}")
	ce.Focused = true
	r := core.Rect{X: 0, Y: 0, W: 500, H: 300}

	// No-op Backspace at (0,0) should NOT push undo snapshot
	ce.CursorLine, ce.CursorCol = 0, 0
	in := core.InputSnapshot{KeyPressed: core.KeyBackspace}
	ce.Update(r, &in, 1.0)
	if ce.CanUndo() {
		t.Fatalf("no-op Backspace at (0,0) pushed an undo snapshot")
	}

	// Type text + Undo + Redo
	in = core.InputSnapshot{TextUTF8: "// hi\n"}
	ce.Update(r, &in, 1.0)
	if !ce.CanUndo() {
		t.Fatalf("expected CanUndo()=true after edit")
	}
	if !ce.Undo() {
		t.Fatalf("Undo() failed")
	}
	if ce.Text() != "package main\nfunc main() {}" {
		t.Fatalf("unexpected Text after Undo: %q", ce.Text())
	}
	if !ce.Redo() {
		t.Fatalf("Redo() failed")
	}

	// Select all + Copy via mock clipboard
	var clip string
	in = core.InputSnapshot{
		KeyPressed:   'a',
		Mods:         core.ModCtrl,
		ClipboardSet: func(s string) { clip = s },
	}
	ce.Update(r, &in, 1.0)
	if !ce.HasSelection() {
		t.Fatalf("expected HasSelection after Ctrl+A")
	}
	in = core.InputSnapshot{
		KeyPressed:   'c',
		Mods:         core.ModCtrl,
		ClipboardSet: func(s string) { clip = s },
	}
	ce.Update(r, &in, 1.0)
	if clip == "" {
		t.Fatalf("expected non-empty clipboard after Ctrl+C")
	}

	// Steady-state Draw must be 0 allocs/run
	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	ce.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8)
	allocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		ce.Draw(u, core.ResolveTheme(nil), r, 0xFF38BDF8)
	})
	if allocs != 0 {
		t.Fatalf("CodeEditor.Draw allocated %.2f times/run, expected 0", allocs)
	}
}

func TestRichTextWordWrapAndZeroAlloc(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	md := "# Заголовок\n\nДовгий український абзац із **жирним текстом** та `inline_code` для перевірки переносу слів.\n\n- Пункт списку один\n- Пункт списку два\n\n```go\nfmt.Println(\"ok\")\n```"
	rt := NewRichText(md)
	if rt.BlockCount() < 5 {
		t.Fatalf("expected >=5 markdown blocks, got %d", rt.BlockCount())
	}

	u := render.NewUIBuilder(1.0)
	wide := core.Rect{X: 0, Y: 0, W: 520, H: 400}
	narrow := core.Rect{X: 0, Y: 0, W: 220, H: 400}

	u.Reset(1.0)
	rt.Draw(u, core.ResolveTheme(nil), wide, 0xFF38BDF8)
	hWide := rt.TotalH

	u.Reset(1.0)
	rt.Draw(u, core.ResolveTheme(nil), narrow, 0xFF38BDF8)
	hNarrow := rt.TotalH

	if hNarrow <= hWide {
		t.Fatalf("expected narrow RichText TotalH (%.1f) > wide TotalH (%.1f) due to word-wrap", hNarrow, hWide)
	}

	// Steady-state Draw at constant width must be 0 allocs/run
	allocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		rt.Draw(u, core.ResolveTheme(nil), narrow, 0xFF38BDF8)
	})
	if allocs != 0 {
		t.Fatalf("RichText.Draw allocated %.2f times/run, expected 0", allocs)
	}
}

func TestDataTableTreeViewScrollContextMenu(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	// DataTable filter & selection
	cols, rows := buildDemoTableData()
	dt := NewDataTable(cols, rows)
	allCount := dt.VisibleCount()
	if allCount < 50 {
		t.Fatalf("expected >=50 demo rows, got %d", allCount)
	}
	dt.FilterQuery = "GPU"
	dt.Rebuild()
	if dt.VisibleCount() >= allCount || dt.VisibleCount() == 0 {
		t.Fatalf("filter 'GPU' did not narrow rows properly: %d / %d", dt.VisibleCount(), allCount)
	}

	// TreeView expand/collapse
	tv := NewTreeView(buildDemoEngineTree())
	tv.SelectedID = "root"
	before := len(tv.flat)
	tv.ToggleSelected()
	after := len(tv.flat)
	if before == after {
		t.Fatalf("TreeView.ToggleSelected did not change visible flat count (%d)", before)
	}

	// ScrollView inertia convergence
	sv := NewScrollView()
	sv.ContentHeight = 1000
	view := core.Rect{X: 0, Y: 0, W: 300, H: 200}
	in := core.InputSnapshot{MouseX: 50, MouseY: 50, ScrollY: 60}
	sv.Update(view, &in, 1.0)
	for range 120 {
		if !sv.StepAnim(view.H, 1.0/60.0) {
			break
		}
	}
	if sv.OffsetY <= 0 {
		t.Fatalf("expected positive ScrollView.OffsetY after wheel scroll, got %.2f", sv.OffsetY)
	}

	// ContextMenu open -> stay open on opening frame -> Esc dismiss
	cm := NewContextMenu()
	fired := false
	cm.Show(40, 40, []ContextMenuItem{{Label: "Test", Action: func() { fired = true }}})
	in = core.InputSnapshot{Width: 800, Height: 600, Clicked: true, MouseX: 40, MouseY: 40}
	cm.Update(&in, 1.0/60.0)
	if !cm.Open {
		t.Fatalf("ContextMenu closed on its own opening frame")
	}
	in = core.InputSnapshot{Width: 800, Height: 600, KeyPressed: core.KeyEsc}
	cm.Update(&in, 1.0/60.0)
	if cm.Open || fired {
		t.Fatalf("expected ContextMenu closed on Esc without firing action")
	}
}

func TestDrawButtonIconOpticalCenterZeroAlloc(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	u := render.NewUIBuilder(1.0)
	r := core.Rect{X: 10, Y: 10, W: 110, H: 32}
	in := &core.InputSnapshot{}
	stL := SecondaryButtonStyle(core.ResolveTheme(nil))
	stL.IconLeft = "camera"
	stR := SecondaryButtonStyle(core.ResolveTheme(nil))
	stR.IconRight = "chevron-down"

	u.Reset(1.0)
	DrawButton(u, r, "PNG", stL, in)
	if u.CmdCount() < 3 {
		t.Fatalf("expected rect + icon lines + text for IconLeft button, got %d cmds", u.CmdCount())
	}
	u.Reset(1.0)
	DrawButton(u, r, "Menu", stR, in)
	if u.CmdCount() < 3 {
		t.Fatalf("expected rect + text + icon lines for IconRight button, got %d cmds", u.CmdCount())
	}

	allocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		DrawButton(u, r, "PNG", stL, in)
		DrawButton(u, r, "Menu", stR, in)
	})
	if allocs != 0 {
		t.Fatalf("DrawButton with icons allocated %.2f times/run, expected 0", allocs)
	}
}

func TestScrollViewImmediateResponse(t *testing.T) {
	sv := NewScrollView()
	sv.ContentHeight = 1000
	view := core.Rect{X: 0, Y: 0, W: 300, H: 200}
	in := core.InputSnapshot{MouseX: 50, MouseY: 50, ScrollY: 100}

	if !sv.Update(view, &in, 1.0) {
		t.Fatal("expected Update to report scroll")
	}
	sv.StepAnim(view.H, 1.0/60.0)
	if sv.OffsetY < sv.TargetY*0.25 {
		t.Fatalf("expected immediate first-frame scroll response >= 25%% of %.1f, got %.2f", sv.TargetY, sv.OffsetY)
	}
	if sv.OffsetY > sv.TargetY {
		t.Fatalf("unexpected overshoot: offset=%.2f target=%.2f", sv.OffsetY, sv.TargetY)
	}
	for range 15 {
		sv.StepAnim(view.H, 1.0/60.0)
		if sv.OffsetY > sv.TargetY {
			t.Fatalf("unexpected overshoot during settle: offset=%.2f target=%.2f", sv.OffsetY, sv.TargetY)
		}
	}
	if sv.TargetY-sv.OffsetY > 0.5 {
		t.Fatalf("expected ScrollView to settle within 15 frames at 60Hz, got offset=%.2f target=%.2f", sv.OffsetY, sv.TargetY)
	}
}

func TestModalDialogBackdropAndOpenFrameGuard(t *testing.T) {
	md := NewModalDialog()
	cancelled := 0
	confirmed := 0
	md.OnCancel = func() { cancelled++ }

	// Opening-frame click outside must not close modal.
	md.Show(ModalOptions{Title: "Erase", Body: "Confirm erase?", ConfirmLabel: "Install", CancelLabel: "Cancel", Danger: true, OnConfirm: func() { confirmed++ }})
	md.OnCancel = func() { cancelled++ }
	in := core.InputSnapshot{Width: 800, Height: 600, MouseX: 10, MouseY: 10, Clicked: true}
	md.Update(&in, 1.0/60.0)
	if !md.Open || cancelled != 0 {
		t.Fatalf("modal closed on opening-frame click (open=%v cancelled=%d)", md.Open, cancelled)
	}

	// Opening with MouseDown=true and releasing on next frame must not close modal.
	md.Show(ModalOptions{Title: "Erase", Body: "Confirm erase?", ConfirmLabel: "Install", CancelLabel: "Cancel", Danger: true, OnConfirm: func() { confirmed++ }})
	md.OnCancel = func() { cancelled++ }
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: 10, MouseY: 10, MouseDown: true, PrevDown: true}
	md.Update(&in, 1.0/60.0)
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: 10, MouseY: 10, MouseDown: false, PrevDown: true, Clicked: true}
	md.Update(&in, 1.0/60.0)
	if !md.Open || cancelled != 0 {
		t.Fatalf("modal closed on release of opening press (open=%v cancelled=%d)", md.Open, cancelled)
	}

	// Settle one idle frame after release.
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: 400, MouseY: 300}
	md.Update(&in, 1.0/60.0)

	// Press inside, release outside must not close modal.
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: 400, MouseY: 300, MouseDown: true, PrevDown: false}
	md.Update(&in, 1.0/60.0)
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: 10, MouseY: 10, MouseDown: false, PrevDown: true, Clicked: true}
	md.Update(&in, 1.0/60.0)
	if !md.Open || cancelled != 0 {
		t.Fatalf("modal closed when press started inside card (open=%v cancelled=%d)", md.Open, cancelled)
	}

	// Press outside, release inside must not close modal.
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: 10, MouseY: 10, MouseDown: true, PrevDown: false}
	md.Update(&in, 1.0/60.0)
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: 400, MouseY: 300, MouseDown: false, PrevDown: true, Clicked: true}
	md.Update(&in, 1.0/60.0)
	if !md.Open || cancelled != 0 {
		t.Fatalf("modal closed when release happened inside card (open=%v cancelled=%d)", md.Open, cancelled)
	}

	// Distinct MouseDown outside followed by Clicked outside cancels modal.
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: 10, MouseY: 10, MouseDown: true, PrevDown: false}
	md.Update(&in, 1.0/60.0)
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: 10, MouseY: 10, MouseDown: false, PrevDown: true, Clicked: true}
	md.Update(&in, 1.0/60.0)
	if md.Open || cancelled != 1 {
		t.Fatalf("expected backdrop click cycle to cancel modal (open=%v cancelled=%d)", md.Open, cancelled)
	}

	// Clicking Confirm after open triggers OnConfirm.
	md.Show(ModalOptions{Title: "Erase", Body: "Confirm erase?", ConfirmLabel: "Install", CancelLabel: "Cancel", Danger: true, OnConfirm: func() { confirmed++ }})
	card := md.cardRect(800, 600)
	cx := int(card.X + card.W - 80)
	cy := int(card.Y + card.H - 30)
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: cx, MouseY: cy}
	md.Update(&in, 1.0/60.0) // consume openedThisFrame
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: cx, MouseY: cy, MouseDown: true, PrevDown: false}
	md.Update(&in, 1.0/60.0)
	in = core.InputSnapshot{Width: 800, Height: 600, MouseX: cx, MouseY: cy, MouseDown: false, PrevDown: true, Clicked: true}
	md.Update(&in, 1.0/60.0)
	if md.Open || confirmed != 1 {
		t.Fatalf("expected confirm button to close and confirm (open=%v confirmed=%d)", md.Open, confirmed)
	}
}

func TestCheckboxDrawZeroAllocAndNoFullWidthBg(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	cb := &Checkbox{Label: "I understand that the selected disk will be erased", Checked: false, Hovered: true}
	r := core.Rect{X: 20, Y: 20, W: 460, H: 24}
	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	cb.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).AccentFill)

	for _, cmd := range u.Cmds() {
		if cmd.Kind == render.CmdRect && cmd.W > 30 {
			t.Fatalf("unexpected wide CmdRect in hovered Checkbox.Draw: w=%.1f h=%.1f", cmd.W, cmd.H)
		}
	}
	allocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		cb.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).AccentFill)
	})
	if allocs != 0 {
		t.Fatalf("Checkbox.Draw allocated %.2f times/run, expected 0", allocs)
	}
}

func TestScrollViewHoverClearedWhileScrolling(t *testing.T) {
	cols, rows := goldenTableFixture()
	// Add extra rows so scrolling actually occurs.
	for i := 7; i <= 30; i++ {
		rows = append(rows, TableRow{ID: i, Cells: []string{"item", "cpu", "1 ms", "OK"}})
	}
	dt := NewDataTable(cols, rows)
	r := core.Rect{X: 0, Y: 0, W: 640, H: 180}
	bodyR := core.Rect{X: r.X + 1, Y: r.Y + dt.HeaderH, W: r.W - 2, H: r.H - dt.HeaderH - 1}
	in := core.InputSnapshot{MouseX: 60, MouseY: int(bodyR.Y + 12)}
	dt.Update(r, &in, 1.0)
	if dt.HoveredRow() < 0 {
		t.Fatalf("expected row hover inside clip rect, got HoverRow=%d", dt.HoveredRow())
	}

	// Scrolling clears hover and marks ScrollView scrolling.
	in.ScrollY = 60
	dt.Update(r, &in, 1.0)
	if !dt.Scroll.IsScrolling() {
		t.Fatal("expected ScrollView.IsScrolling() true after wheel scroll")
	}
	if dt.HoveredRow() != -1 {
		t.Fatalf("expected DataTable.HoverRow cleared while scrolling, got %d", dt.HoveredRow())
	}

	// Hover outside ClipRect top edge (inside outer 2px border) is ignored after settle.
	for range 60 {
		if !dt.Scroll.StepAnim(bodyR.H, 1.0/60.0) {
			break
		}
	}
	if dt.Scroll.IsScrolling() {
		t.Fatal("expected ScrollView.IsScrolling() false after settle")
	}
	in = core.InputSnapshot{MouseX: 60, MouseY: int(bodyR.Y)}
	dt.Update(r, &in, 1.0)
	if dt.HoveredRow() != -1 {
		t.Fatalf("expected hover outside ClipRect ignored, got %d", dt.HoveredRow())
	}

	// TreeView clears hover while scrolling.
	roots := goldenTreeFixture()
	for i := range 20 {
		roots[0].Children = append(roots[0].Children, &TreeNode{ID: string(rune('a' + i)), Label: "node"})
	}
	tv := NewTreeView(roots)
	tvR := core.Rect{X: 0, Y: 0, W: 300, H: 150}
	in = core.InputSnapshot{MouseX: 40, MouseY: 40}
	tv.Update(tvR, &in, 1.0)
	if tv.HoveredIndex() < 0 {
		t.Fatalf("expected TreeView hover before scroll, got %d", tv.HoveredIndex())
	}
	in.ScrollY = 50
	tv.Update(tvR, &in, 1.0)
	if tv.HoveredIndex() != -1 {
		t.Fatalf("expected TreeView.HoverIdx cleared while scrolling, got %d", tv.HoveredIndex())
	}
}
