package widgets

import (
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestWindowBarFixedSizeHidesMaximizeAndShiftsMinimize(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	const winW = float32(800)
	in := &core.InputSnapshot{IsCSD: true, Scale: 1.0}
	th := core.DefaultDarkTheme()

	wbRes := &WindowBar{Title: "Resizable"}
	minRes, maxRes, closeRes := wbRes.buttonRects(winW)
	if maxRes.W <= 0 || maxRes.H <= 0 {
		t.Fatalf("resizable WindowBar expected visible maximize rect, got %+v", maxRes)
	}
	if minRes.X >= maxRes.X || maxRes.X >= closeRes.X {
		t.Fatalf("resizable button order wrong: min=%+v max=%+v close=%+v", minRes, maxRes, closeRes)
	}

	wbFix := &WindowBar{Title: "Fixed", FixedSize: true}
	minFix, maxFix, closeFix := wbFix.buttonRects(winW)
	if maxFix.W != 0 || maxFix.H != 0 {
		t.Fatalf("fixed WindowBar expected empty maximize rect, got %+v", maxFix)
	}
	if closeFix != closeRes {
		t.Fatalf("fixed close rect shifted: got %+v want %+v", closeFix, closeRes)
	}
	if minFix.X != closeFix.X-minFix.W-4 {
		t.Fatalf("fixed minimize rect expected adjacent to close: got min=%+v close=%+v", minFix, closeFix)
	}

	uRes := render.NewUIBuilder(1.0)
	wbRes.Draw(uRes, &th, winW, in, th.Accent)
	uFix := render.NewUIBuilder(1.0)
	wbFix.Draw(uFix, &th, winW, in, th.Accent)

	if uFix.CmdCount() >= uRes.CmdCount() {
		t.Fatalf("fixed WindowBar should emit fewer draw commands than resizable (fixed=%d resizable=%d)",
			uFix.CmdCount(), uRes.CmdCount())
	}

	var got []core.WindowAction
	in.WindowAction = func(a core.WindowAction) { got = append(got, a) }
	in.Clicked = true

	// Clicking old maximize slot on fixed WindowBar triggers Minimize (shifted right), never ToggleMax.
	in.MouseX = int(maxRes.X + maxRes.W*0.5)
	in.MouseY = int(maxRes.Y + maxRes.H*0.5)
	wbFix.Update(winW, in)
	if len(got) != 1 || got[0] != core.WinMinimize {
		t.Fatalf("clicking shifted minimize slot got actions %v, want [WinMinimize]", got)
	}

	got = got[:0]
	in.MouseX = int(closeFix.X + closeFix.W*0.5)
	in.MouseY = int(closeFix.Y + closeFix.H*0.5)
	wbFix.Update(winW, in)
	if len(got) != 1 || got[0] != core.WinClose {
		t.Fatalf("clicking close slot got actions %v, want [WinClose]", got)
	}
}

func TestWindowBarFixedSizeDisablesResizeEdgeAndDoubleClickMax(t *testing.T) {
	const w, h = float32(640), float32(480)
	wbRes := &WindowBar{Title: "Resizable"}
	wbFix := &WindowBar{Title: "Fixed", FixedSize: true}

	points := [][2]float32{
		{2, 2},
		{w - 2, 2},
		{2, h - 2},
		{w - 2, h - 2},
		{w * 0.5, 2},
		{w * 0.5, h - 2},
		{2, h * 0.5},
		{w - 2, h * 0.5},
	}
	for _, p := range points {
		eRes, cRes := wbRes.DetectResizeEdge(p[0], p[1], w, h, true, false)
		if eRes == core.EdgeNone || cRes == core.CursorDefault {
			t.Fatalf("resizable DetectResizeEdge(%.0f,%.0f) expected active edge, got %v/%v", p[0], p[1], eRes, cRes)
		}
		eFix, cFix := wbFix.DetectResizeEdge(p[0], p[1], w, h, true, false)
		if eFix != core.EdgeNone || cFix != core.CursorDefault {
			t.Fatalf("fixed DetectResizeEdge(%.0f,%.0f) got %v/%v, want EdgeNone/CursorDefault", p[0], p[1], eFix, cFix)
		}
	}

	// Double-click titlebar drag area: resizable emits WinMove then WinToggleMax; fixed emits WinMove twice.
	var actionsRes []core.WindowAction
	inRes := &core.InputSnapshot{
		IsCSD:        true,
		MouseX:       180,
		MouseY:       16,
		MouseDown:    true,
		PrevDown:     false,
		WindowAction: func(a core.WindowAction) { actionsRes = append(actionsRes, a) },
	}
	wbRes.Update(w, inRes)
	wbRes.Update(w, inRes)
	if len(actionsRes) != 2 || actionsRes[0] != core.WinMove || actionsRes[1] != core.WinToggleMax {
		t.Fatalf("resizable titlebar double-click got %v, want [WinMove WinToggleMax]", actionsRes)
	}

	var actionsFix []core.WindowAction
	inFix := &core.InputSnapshot{
		IsCSD:        true,
		MouseX:       180,
		MouseY:       16,
		MouseDown:    true,
		PrevDown:     false,
		WindowAction: func(a core.WindowAction) { actionsFix = append(actionsFix, a) },
	}
	wbFix.Update(w, inFix)
	wbFix.Update(w, inFix)
	if len(actionsFix) != 2 || actionsFix[0] != core.WinMove || actionsFix[1] != core.WinMove {
		t.Fatalf("fixed titlebar double-click got %v, want [WinMove WinMove]", actionsFix)
	}
}

func TestDetectResizeEdgeAndWindowBarBounds(t *testing.T) {
	const w, h = float32(640), float32(480)
	oob := [][2]float32{
		{-5, -5},
		{-1, 20},
		{20, -1},
		{w + 5, 20},
		{20, h + 5},
		{w + 10, h + 10},
	}
	for _, p := range oob {
		e, c := DetectResizeEdge(p[0], p[1], w, h, true, false)
		if e != core.EdgeNone || c != core.CursorDefault {
			t.Fatalf("DetectResizeEdge(%.0f,%.0f) out-of-bounds got %v/%v, want EdgeNone/CursorDefault", p[0], p[1], e, c)
		}
	}

	wb := &WindowBar{Title: "Bounds"}
	in := &core.InputSnapshot{IsCSD: true, MouseX: -10, MouseY: 10, Clicked: true}
	if consumed, _ := wb.Update(w, in); consumed {
		t.Fatal("WindowBar.Update must not consume clicks with negative MouseX")
	}
	in.MouseX = int(w) + 10
	if consumed, _ := wb.Update(w, in); consumed {
		t.Fatal("WindowBar.Update must not consume clicks past window width")
	}
	if consumed, _ := wb.Update(w, nil); consumed {
		t.Fatal("WindowBar.Update must return false for nil InputSnapshot")
	}
}

func TestWindowBarCloseDisabledIgnoresClickAndSuppressesHover(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	const winW = float32(800)
	th := core.DefaultDarkTheme()
	wb := &WindowBar{Title: "Locked", CloseDisabled: true}
	_, _, closeR := wb.buttonRects(winW)
	cx := int(closeR.X + closeR.W*0.5)
	cy := int(closeR.Y + closeR.H*0.5)

	actions := 0
	in := &core.InputSnapshot{
		IsCSD:        true,
		Scale:        1.0,
		MouseX:       cx,
		MouseY:       cy,
		Clicked:      true,
		WindowAction: func(a core.WindowAction) { actions++ },
	}
	consumed, redraw := wb.Update(winW, in)
	if !consumed || redraw {
		t.Fatalf("CloseDisabled Update = (%v, %v), want (true, false)", consumed, redraw)
	}
	if actions != 0 {
		t.Fatalf("CloseDisabled must ignore close click, got %d actions", actions)
	}

	uDis := render.NewUIBuilder(1.0)
	wb.Draw(uDis, &th, winW, in, th.Accent)
	disabledFg := core.WithAlpha(th.TextMuted, 128)
	sawDisabledGlyph := false
	for _, cmd := range uDis.Cmds() {
		if cmd.Color == th.CloseHoverBg || cmd.Color == th.CloseHoverFg {
			t.Fatalf("CloseDisabled must suppress close hover highlight, got color 0x%08X", cmd.Color)
		}
		if cmd.Kind == 6 && cmd.Color == disabledFg {
			sawDisabledGlyph = true
		}
	}
	if !sawDisabledGlyph {
		t.Fatal("expected CloseDisabled X glyph lines to use muted disabled foreground")
	}

	// Enabling close restores hover highlight and WinClose action.
	wb.CloseDisabled = false
	var got []core.WindowAction
	in.WindowAction = func(a core.WindowAction) { got = append(got, a) }
	consumed, redraw = wb.Update(winW, in)
	if !consumed || !redraw || len(got) != 1 || got[0] != core.WinClose {
		t.Fatalf("enabled close click got consumed=%v redraw=%v actions=%v", consumed, redraw, got)
	}
	uEn := render.NewUIBuilder(1.0)
	wb.Draw(uEn, &th, winW, in, th.Accent)
	sawHoverBg := false
	for _, cmd := range uEn.Cmds() {
		if cmd.Color == th.CloseHoverBg {
			sawHoverBg = true
			break
		}
	}
	if !sawHoverBg {
		t.Fatal("expected enabled close hover to draw CloseHoverBg")
	}

	// Verify 0 heap allocations in Draw for both states.
	uDis.Reset(1.0)
	wb.CloseDisabled = true
	if allocs := testing.AllocsPerRun(100, func() {
		uDis.Reset(1.0)
		wb.Draw(uDis, &th, winW, in, th.Accent)
	}); allocs != 0 {
		t.Fatalf("WindowBar.Draw (CloseDisabled=true) allocated %.2f times/run", allocs)
	}
	wb.CloseDisabled = false
	if allocs := testing.AllocsPerRun(100, func() {
		uDis.Reset(1.0)
		wb.Draw(uDis, &th, winW, in, th.Accent)
	}); allocs != 0 {
		t.Fatalf("WindowBar.Draw (CloseDisabled=false) allocated %.2f times/run", allocs)
	}
}
