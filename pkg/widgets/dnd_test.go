package widgets

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestTreeViewInternalReorderAndZeroAlloc(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	roots := []*TreeNode{
		{ID: "a", Label: "Alpha"},
		{ID: "b", Label: "Beta"},
		{ID: "c", Label: "Gamma"},
	}
	tv := NewTreeView(roots)
	tv.Reorderable = true
	var gotFrom, gotTo int = -1, -1
	tv.OnReorder = func(fromIdx, toIdx int) {
		gotFrom, gotTo = fromIdx, toIdx
	}

	r := core.Rect{X: 0, Y: 0, W: 280, H: 200}
	// Press on row 0 ("Alpha")
	in := core.InputSnapshot{MouseX: 40, MouseY: int(4 + tv.RowHeight*0.5), MouseDown: true, PrevDown: false}
	tv.Update(r, &in, 1.0)
	// Drag to row 2 ("Gamma")
	in = core.InputSnapshot{MouseX: 40, MouseY: int(4 + tv.RowHeight*2.5), MouseDown: true, PrevDown: true}
	tv.Update(r, &in, 1.0)
	if !tv.draggingNode {
		t.Fatal("expected TreeView draggingNode=true after dragging past threshold")
	}

	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	tv.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent)
	allocs := testing.AllocsPerRun(100, func() {
		u.Reset(1.0)
		tv.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent)
	})
	if allocs != 0 {
		t.Fatalf("TreeView.Draw allocated %.2f times/run while dragging, expected 0", allocs)
	}

	// Release to commit reorder
	in = core.InputSnapshot{MouseX: 40, MouseY: int(4 + tv.RowHeight*2.5), MouseDown: false, PrevDown: true}
	changed, _ := tv.Update(r, &in, 1.0)
	if !changed || gotFrom != 0 || gotTo != 2 {
		t.Fatalf("expected reorder (0->2), got changed=%v from=%d to=%d", changed, gotFrom, gotTo)
	}
	if tv.Roots[0].ID != "b" || tv.Roots[1].ID != "c" || tv.Roots[2].ID != "a" {
		t.Fatalf("unexpected root order: %s, %s, %s", tv.Roots[0].ID, tv.Roots[1].ID, tv.Roots[2].ID)
	}
}

func TestDataTableInternalReorderAndZeroAlloc(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	cols := []TableColumn{{Title: "Name", Width: 160, Sortable: true}}
	rows := []TableRow{
		{ID: 1, Cells: []string{"Alpha"}},
		{ID: 2, Cells: []string{"Beta"}},
		{ID: 3, Cells: []string{"Gamma"}},
	}
	dt := NewDataTable(cols, rows)
	dt.Reorderable = true
	var gotFrom, gotTo int = -1, -1
	dt.OnReorder = func(fromRow, toRow int) {
		gotFrom, gotTo = fromRow, toRow
	}

	r := core.Rect{X: 0, Y: 0, W: 280, H: 200}
	y0 := int(dt.HeaderH + dt.RowHeight*0.5)
	y2 := int(dt.HeaderH + dt.RowHeight*2.5)

	in := core.InputSnapshot{MouseX: 40, MouseY: y0, MouseDown: true, PrevDown: false}
	dt.Update(r, &in, 1.0)
	in = core.InputSnapshot{MouseX: 40, MouseY: y2, MouseDown: true, PrevDown: true}
	dt.Update(r, &in, 1.0)
	if !dt.draggingRow {
		t.Fatal("expected DataTable draggingRow=true after dragging past threshold")
	}

	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	dt.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent, false)
	allocs := testing.AllocsPerRun(100, func() {
		u.Reset(1.0)
		dt.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent, false)
	})
	if allocs != 0 {
		t.Fatalf("DataTable.Draw allocated %.2f times/run while dragging, expected 0", allocs)
	}

	in = core.InputSnapshot{MouseX: 40, MouseY: y2, MouseDown: false, PrevDown: true}
	changed, _, _ := dt.Update(r, &in, 1.0)
	if !changed || gotFrom != 0 || gotTo != 2 {
		t.Fatalf("expected reorder (0->2), got changed=%v from=%d to=%d", changed, gotFrom, gotTo)
	}
	if dt.Rows[0].ID != 2 || dt.Rows[1].ID != 3 || dt.Rows[2].ID != 1 {
		t.Fatalf("unexpected row order: %d, %d, %d", dt.Rows[0].ID, dt.Rows[1].ID, dt.Rows[2].ID)
	}
	if dt.SortCol != -1 {
		t.Fatalf("expected SortCol=-1 after manual row reorder, got %d", dt.SortCol)
	}
}
