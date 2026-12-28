package widgets

import (
	"testing"
	"time"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestToastZOrderAfterContentAndUnclipped(t *testing.T) {
	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	th := core.ResolveTheme(nil)

	// Draw main content including a RichText panel with a fenced code block.
	md := "# Docs\n\n```go\nui.Run(ui.Config{Title: \"very_long_line_exceeding_container\"}, nil)\n```\n"
	rt := NewRichText(md)
	rt.Draw(u, th, core.Rect{X: 20, Y: 60, W: 360, H: 240}, th.Accent)
	contentEnd := u.CmdCount()
	if contentEnd == 0 {
		t.Fatal("expected RichText to emit draw commands")
	}

	// Verify clip stack is balanced (0) before final overlay pass.
	clipDepth := 0
	cmds := u.Cmds()
	for i := range contentEnd {
		if cmds[i].Kind == render.CmdClipPush {
			clipDepth++
		} else if cmds[i].Kind == render.CmdClipPop {
			clipDepth--
		}
	}
	if clipDepth != 0 {
		t.Fatalf("unbalanced clip stack before Toast pass: depth=%d", clipDepth)
	}

	// Draw Toast in final overlay pass.
	tm := NewToastManager()
	tm.Push(ToastSuccess, "PNG", "Saved tiven_studio.png", 3*time.Second)
	tm.Draw(u, th, 800, 600)

	if u.CmdCount() <= contentEnd {
		t.Fatal("expected Toast to emit draw commands after content")
	}
	cmds = u.Cmds()
	sawGlass := false
	sawShadow := false
	sawText := false
	for i := contentEnd; i < len(cmds); i++ {
		switch cmds[i].Kind {
		case render.CmdGlass:
			sawGlass = true
		case render.CmdShadow:
			sawShadow = true
		case render.CmdText:
			sawText = true
		}
	}
	if !sawShadow || !sawGlass || !sawText {
		t.Fatalf("expected Toast shadow/glass/text after contentEnd=%d (shadow=%v glass=%v text=%v)",
			contentEnd, sawShadow, sawGlass, sawText)
	}
}

func TestRichTextCodeBlockClipsLongLines(t *testing.T) {
	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	th := core.ResolveTheme(nil)

	md := "```go\nui.Run(ui.Config{Title: \"very_long_line_that_exceeds_code_box_width\"})\n```"
	rt := NewRichText(md)
	r := core.Rect{X: 16, Y: 16, W: 220, H: 160}
	rt.Draw(u, th, r, th.Accent)

	cmds := u.Cmds()
	foundClip := false
	for i := 0; i < len(cmds)-2; i++ {
		if cmds[i].Kind == render.CmdClipPush && cmds[i].W < r.W {
			// Verify a CmdText lies directly inside this tight clip followed by CmdClipPop.
			hasText := false
			for j := i + 1; j < len(cmds); j++ {
				if cmds[j].Kind == render.CmdText {
					hasText = true
				} else if cmds[j].Kind == render.CmdClipPop {
					if hasText {
						foundClip = true
					}
					break
				}
			}
			if foundClip {
				break
			}
		}
	}
	if !foundClip {
		t.Fatal("expected fenced code block text to be wrapped in tight PushClip/PopClip")
	}
}

func TestToastAvoidsDevToolsPanel(t *testing.T) {
	dev := NewDevToolsOverlay()
	dev.Open = true
	winW, winH := float32(1040), float32(650)
	dr := dev.PanelRect(winW, winH)
	if dr.W <= 0 || dr.H <= 0 {
		t.Fatal("expected non-empty PanelRect when DevTools is open")
	}

	tm := NewToastManager()
	tm.Push(ToastSuccess, "PNG", "Saved", 3*time.Second)
	offset := dr.H + 12
	tw, cardH, startY, _ := tm.toastLayout(winW, winH, offset)
	toastR := core.Rect{X: winW - 18 - tw, Y: startY, W: tw, H: cardH}
	if toastR.Y+toastR.H > dr.Y && toastR.Y < dr.Y+dr.H && toastR.X+toastR.W > dr.X && toastR.X < dr.X+dr.W {
		t.Fatalf("toast %+v overlaps DevTools panel %+v", toastR, dr)
	}
	// Also test expanded Time-Travel height wraps cleanly to top-right below WindowBar.
	dev.Recording = true
	drExp := dev.PanelRect(winW, winH)
	offsetExp := drExp.H + 12
	_, _, startYExp, stepYExp := tm.toastLayout(winW, winH, offsetExp)
	if startYExp < 48 {
		t.Fatalf("expanded toast offset clipped under WindowBar: startY=%.1f", startYExp)
	}
	if startYExp+cardH > drExp.Y && startYExp < drExp.Y+drExp.H {
		t.Fatalf("expanded toast overlaps DevTools: startY=%.1f stepY=%.1f drExp=%+v", startYExp, stepYExp, drExp)
	}
}

func TestContextMenuAutoWidthNoOverlapZeroAlloc(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	cm := NewContextMenu()
	items := []ContextMenuItem{
		{Label: "Короткий", Shortcut: "T"},
		{Label: "Відкрити діалог конфігурації", Shortcut: "Ctrl+E"},
	}
	cm.Show(40, 40, items)
	r := cm.menuRect(1040, 650, 1.0)
	lw, _ := render.MeasureText(items[1].Label, core.FontSans, 13, 1.0)
	sw, _ := render.MeasureText(items[1].Shortcut, core.FontMono, 11, 1.0)
	if r.W < 14+lw+24+sw+14-0.5 {
		t.Fatalf("ContextMenu width %.1f too narrow for label %.1f + gap 24 + shortcut %.1f", r.W, lw, sw)
	}

	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	cm.Draw(u, core.ResolveTheme(nil), 1040, 650, core.ResolveTheme(nil).AccentFill)
	allocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		cm.Draw(u, core.ResolveTheme(nil), 1040, 650, core.ResolveTheme(nil).AccentFill)
	})
	if allocs != 0 {
		t.Fatalf("ContextMenu.Draw allocated %.2f times/run, expected 0", allocs)
	}
}
