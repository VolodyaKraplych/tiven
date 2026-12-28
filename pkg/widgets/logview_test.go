package widgets

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestLogViewRingAutoScrollAndRace(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	lv := NewLogView(8)
	for i := range 12 {
		lv.Append(LogLevel(i%3), fmt.Sprintf("msg %d", i))
	}
	if lv.Len() != 8 {
		t.Fatalf("expected ring buffer capped at 8, got %d", lv.Len())
	}

	var copied string
	in := core.InputSnapshot{ClipboardSet: func(s string) { copied = s }}
	if !lv.CopyAll(&in) || !strings.Contains(copied, "msg 11") || strings.Contains(copied, "msg 0") {
		t.Fatalf("unexpected CopyAll output: %q", copied)
	}

	// Verify auto-scroll pauses on upward scroll and resumes when returning near bottom.
	r := core.Rect{X: 0, Y: 0, W: 480, H: 80}
	u := render.NewUIBuilder(1.0)
	lv.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent)
	lv.StepAnim(r, 0.016)
	if lv.Scroll.OffsetY <= 0 {
		t.Fatalf("expected auto-scroll to advance OffsetY, got %.2f", lv.Scroll.OffsetY)
	}
	scrollUp := core.InputSnapshot{MouseX: 20, MouseY: 20, ScrollY: -40}
	lv.Update(r, &scrollUp)
	if !lv.userPaused {
		t.Fatal("expected userPaused=true after scrolling up")
	}

	// Verify concurrent Append / Clear / Draw safety under -race.
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 200 {
			lv.Append(LogLevel(i%3), "bg line")
			if i == 100 {
				lv.Clear()
			}
		}
	})
	wg.Go(func() {
		b := render.NewUIBuilder(1.0)
		for range 120 {
			b.Reset(1.0)
			lv.Draw(b, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent)
		}
	})
	wg.Wait()

	// Verify steady-state Draw performs 0 heap allocations.
	lv.Clear()
	for range 20 {
		lv.Append(LogInfo, "steady log entry")
	}
	u.Reset(1.0)
	lv.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent)
	allocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		lv.Draw(u, core.ResolveTheme(nil), r, core.ResolveTheme(nil).Accent)
	})
	if allocs != 0 {
		t.Fatalf("LogView.Draw allocated %.2f times/run, expected 0", allocs)
	}
}
