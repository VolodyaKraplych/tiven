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
