package widgets

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestWidgetsZeroValueSafety(t *testing.T) {
	u := render.NewUIBuilder(1.0)
	r := core.Rect{X: 0, Y: 0, W: 320, H: 200}
	in := &core.InputSnapshot{Width: 320, Height: 200, Scale: 1.0}

	var nilIn *core.InputSnapshot
	if nilIn.JustPressed() {
		t.Fatal("nil InputSnapshot.JustPressed must be false")
	}

	dt := &DataTable{}
	dt.Update(r, nil, 1.0)
	dt.Update(r, in, 1.0)
	dt.StepAnim(r, 0.016)
	dt.Draw(u, nil, r, 0, true)

	tv := &TreeView{}
	tv.Update(r, nil, 1.0)
	tv.Update(r, in, 1.0)
	tv.StepAnim(r, 0.016)
	tv.Draw(u, nil, r, 0)

	ce := &CodeEditor{}
	ce.Update(r, nil, 1.0)
	ce.Update(r, in, 1.0)
	ce.StepAnim(r, 0.016)
	ce.Draw(u, nil, r, 0)

	rt := &RichText{}
	rt.Update(r, nil, 1.0)
	rt.Update(r, in, 1.0)
	rt.StepAnim(r, 0.016)
	rt.Draw(u, nil, r, 0)

	lv := &LogView{}
	lv.Update(r, nil)
	lv.Update(r, in)
	lv.StepAnim(r, 0.016)
	lv.Draw(u, nil, r, 0)

	rg := &RadioGroup{Options: []string{"A", "B"}}
	rg.Update(r, nil)
	rg.Update(r, in)
	rg.StepAnim(0.016)
	rg.Draw(u, nil, r, 0)

	cp := &ColorPicker{}
	cp.Draw(u, nil, nil, r)
	cp.Draw(u, nil, in, r)

	dp := &DatePicker{}
	dp.Draw(u, nil, nil, r, 0)
	dp.Draw(u, nil, in, r, 0)

	ng := &NodeGraphEditor{}
	ng.Draw(u, nil, nil, r, 0)
	ng.Draw(u, nil, in, r, 0)

	md := &ModalDialog{}
	md.Update(in, 0.016)
	md.Draw(u, nil, 320, 200, in, 0)

	lc := &LiveChart{}
	lc.Update(r, nil)
	lc.Update(r, in)
	lc.Draw(u, nil, r)

	ti := &TextInput{}
	ti.Update(r, nil)
	ti.Update(r, in)
	ti.Draw(u, nil, r, 0)

	ta := &TextArea{}
	ta.Update(r, nil)
	ta.Update(r, in)
	ta.Draw(u, nil, r, 0)
}

func TestRegressionSafetyAndWidgetBehavior(t *testing.T) {
	in := &core.InputSnapshot{Width: 400, Height: 300, Scale: 1.0}

	// Zero-value ModalDialog and ContextMenu Show must initialize springs so animations settle.
	var md ModalDialog
	md.Show(ModalOptions{Title: "Confirm", Body: "Proceed?"})
	settled := false
	for range 200 {
		if _, redraw := md.Update(in, 0.016); !redraw {
			settled = true
			break
		}
	}
	if !settled {
		t.Fatal("zero-value ModalDialog.Show failed to settle spring animation")
	}

	var cm ContextMenu
	cm.Show(10, 10, []ContextMenuItem{{Label: "Copy"}})
	settled = false
	for range 200 {
		if _, redraw := cm.Update(in, 0.016); !redraw {
			settled = true
			break
		}
	}
	if !settled {
		t.Fatal("zero-value ContextMenu.Show failed to settle spring animation")
	}

	// Zero-value LogView Append/Clear must not panic.
	var lv LogView
	lv.Append(LogInfo, "hello")
	if lv.Len() != 1 {
		t.Fatalf("LogView.Len() = %d, want 1", lv.Len())
	}
	lv.Clear()
	if lv.Len() != 0 {
		t.Fatalf("LogView.Len() after Clear = %d, want 0", lv.Len())
	}

	// Disabled Toggle clears hover and requests redraw once.
	tg := NewToggle("Test", false)
	tg.Hovered = true
	tg.Disabled = true
	if _, redraw := tg.Update(core.Rect{X: 0, Y: 0, W: 100, H: 30}, in); !redraw {
		t.Fatal("disabled Toggle with Hovered=true must return redraw=true when clearing hover")
	}
	if tg.Hovered {
		t.Fatal("disabled Toggle must clear Hovered")
	}

	// DataTable mixed numeric/text sort must not panic on short Numeric slice and must stay ordered.
	dt := NewDataTable(
		[]TableColumn{{Title: "Val", Width: 100, Sortable: true}},
		[]TableRow{
			{ID: 1, Cells: []string{"beta"}, HasNumeric: []bool{false}},
			{ID: 2, Cells: []string{"10"}, HasNumeric: []bool{true}, Numeric: []float64{10}},
			{ID: 3, Cells: []string{"alpha"}, HasNumeric: []bool{false}},
			{ID: 4, Cells: []string{"2"}, HasNumeric: []bool{true}, Numeric: []float64{2}},
			{ID: 5, Cells: []string{"bad"}, HasNumeric: []bool{true}, Numeric: nil},
		},
	)
	if dt.VisibleCount() != 5 {
		t.Fatalf("VisibleCount = %d, want 5", dt.VisibleCount())
	}
	if dt.Rows[dt.visible[0]].ID != 4 || dt.Rows[dt.visible[1]].ID != 2 {
		t.Fatalf("numeric rows expected first sorted [4,2], got [%d,%d]",
			dt.Rows[dt.visible[0]].ID, dt.Rows[dt.visible[1]].ID)
	}

	// Password TextInput must block Ctrl+C and Ctrl+X clipboard leaks.
	copied := ""
	pw := NewTextInput("Password", 13)
	pw.Password = true
	pw.Focused = true
	pw.SetValue("s3cr3t")
	pwIn := &core.InputSnapshot{
		Width:        200,
		Height:       40,
		Scale:        1.0,
		Mods:         core.ModCtrl,
		KeyPressed:   'c',
		ClipboardSet: func(s string) { copied = s },
	}
	pw.Update(core.Rect{X: 0, Y: 0, W: 200, H: 40}, pwIn)
	if copied != "" {
		t.Fatalf("password TextInput leaked %q on Ctrl+C", copied)
	}
	pwIn.KeyPressed = 'x'
	pw.Update(core.Rect{X: 0, Y: 0, W: 200, H: 40}, pwIn)
	if copied != "" || pw.Value() != "s3cr3t" {
		t.Fatalf("password TextInput leaked/cut on Ctrl+X: copied=%q val=%q", copied, pw.Value())
	}

	// CodeEditor Tab respects TabSize and Enter scans indent only up to cursor.
	ce := NewCodeEditor("go", "  hello")
	ce.TabSize = 2
	ce.Focused = true
	ce.CursorLine = 0
	ce.CursorCol = 1
	ce.Update(core.Rect{X: 0, Y: 0, W: 300, H: 120}, &core.InputSnapshot{KeyPressed: core.KeyEnter}, 1.0)
	if ce.LineText(0) != " " || ce.LineText(1) != "  hello" {
		t.Fatalf("CodeEditor Enter indent mismatch: line0=%q line1=%q", ce.LineText(0), ce.LineText(1))
	}
	ce.CursorLine = 0
	ce.CursorCol = 0
	ce.Update(core.Rect{X: 0, Y: 0, W: 300, H: 120}, &core.InputSnapshot{KeyPressed: core.KeyTab}, 1.0)
	if ce.LineText(0) != "   " {
		t.Fatalf("CodeEditor Tab with TabSize=2 expected 3 spaces on line0, got %q", ce.LineText(0))
	}
}
