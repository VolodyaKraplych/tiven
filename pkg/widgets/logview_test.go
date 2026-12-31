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

func TestLogViewShrinkAndReflowPreservesAutoScroll(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	lv := NewLogView(64)
	for i := range 40 {
		lv.Append(LogInfo, fmt.Sprintf("line %d", i))
	}

	u := render.NewUIBuilder(1.0)
	th := core.ResolveTheme(nil)

	// Start in a tall viewport where everything fits (maxScroll == 0).
	tall := core.Rect{X: 0, Y: 0, W: 640, H: 900}
	in := core.InputSnapshot{MouseX: 20, MouseY: 20}
	lv.Update(tall, &in)
	lv.StepAnim(tall, 0.016)
	u.Reset(1.0)
	lv.Draw(u, th, tall, th.Accent)
	if !lv.IsAutoScrolling() || lv.Scroll.OffsetY != 0 {
		t.Fatalf("expected tall viewport auto-scrolling at 0, got active=%v off=%.2f", lv.IsAutoScrolling(), lv.Scroll.OffsetY)
	}

	// Shrink/unmaximize while hovering inside the view (no wheel/drag/key scroll).
	shrunk := core.Rect{X: 0, Y: 0, W: 480, H: 160}
	inResize := core.InputSnapshot{MouseX: 20, MouseY: 20, Resized: true}
	lv.Update(shrunk, &inResize)
	lv.StepAnim(shrunk, 0.016)
	u.Reset(1.0)
	lv.Draw(u, th, shrunk, th.Accent)

	wantMax := float32(40)*lv.RowHeight + 8 - (shrunk.H - 4)
	if !lv.AutoScroll || !lv.IsAutoScrolling() || lv.userPaused {
		t.Fatalf("expected auto-scroll preserved after shrink, got AutoScroll=%v paused=%v", lv.AutoScroll, lv.userPaused)
	}
	if lv.Scroll.OffsetY != wantMax || lv.Scroll.TargetY != wantMax {
		t.Fatalf("expected pinned at bottom %.1f after shrink, got off=%.1f target=%.1f", wantMax, lv.Scroll.OffsetY, lv.Scroll.TargetY)
	}

	// Shrink again with mouse outside and simulate line reflow / height growth via RowHeight.
	lv.RowHeight = 28
	smaller := core.Rect{X: 0, Y: 0, W: 360, H: 100}
	inOutside := core.InputSnapshot{MouseX: 500, MouseY: 500, Resized: true}
	lv.Update(smaller, &inOutside)
	lv.StepAnim(smaller, 0.016)
	u.Reset(1.0)
	lv.Draw(u, th, smaller, th.Accent)

	wantMax2 := float32(40)*lv.RowHeight + 8 - (smaller.H - 4)
	if !lv.AutoScroll || !lv.IsAutoScrolling() || lv.userPaused {
		t.Fatalf("expected auto-scroll preserved after reflow+shrink, got AutoScroll=%v paused=%v", lv.AutoScroll, lv.userPaused)
	}
	if lv.Scroll.OffsetY != wantMax2 || lv.Scroll.TargetY != wantMax2 {
		t.Fatalf("expected pinned at bottom %.1f after reflow+shrink, got off=%.1f target=%.1f", wantMax2, lv.Scroll.OffsetY, lv.Scroll.TargetY)
	}
}

func TestLogViewExplicitUserScrollUpDisengagesAutoScroll(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	resetBottom := func() (*LogView, core.Rect, float32) {
		lv := NewLogView(64)
		for i := range 30 {
			lv.Append(LogInfo, fmt.Sprintf("entry %d", i))
		}
		r := core.Rect{X: 0, Y: 0, W: 480, H: 160}
		lv.StepAnim(r, 0.016)
		maxY := float32(30)*lv.RowHeight + 8 - (r.H - 4)
		return lv, r, maxY
	}

	// 1. Mouse wheel up (small notch must stay paused across StepAnim and Append).
	lv, r, maxY := resetBottom()
	wheelUp := core.InputSnapshot{MouseX: 40, MouseY: 40, ScrollY: -24}
	lv.Update(r, &wheelUp)
	if lv.IsAutoScrolling() || !lv.userPaused {
		t.Fatal("expected wheel up to disengage auto-scroll")
	}
	lv.StepAnim(r, 0.016)
	if lv.IsAutoScrolling() || !lv.userPaused {
		t.Fatal("expected first StepAnim frame after wheel up to keep auto-scroll paused")
	}
	lv.Append(LogInfo, "new line while paused")
	if lv.Scroll.TargetY >= maxY {
		t.Fatalf("expected paused LogView not to jump to bottom on Append, target=%.1f max=%.1f", lv.Scroll.TargetY, maxY)
	}

	// Shrinking while user-paused must keep userPaused=true and stay away from bottom.
	prevOff := lv.Scroll.OffsetY
	shrunk := core.Rect{X: 0, Y: 0, W: 480, H: 120}
	inResize := core.InputSnapshot{MouseX: 40, MouseY: 40, Resized: true}
	lv.Update(shrunk, &inResize)
	lv.StepAnim(shrunk, 0.016)
	if lv.IsAutoScrolling() || !lv.userPaused {
		t.Fatal("expected shrink while paused to keep auto-scroll paused")
	}
	if lv.Scroll.OffsetY > prevOff+1 {
		t.Fatalf("expected paused LogView not to jump down on shrink, prev=%.1f now=%.1f", prevOff, lv.Scroll.OffsetY)
	}

	// 2. Scrollbar drag/click above thumb.
	lv, r, _ = resetBottom()
	inner := logInnerRect(r)
	barX := int(inner.X + inner.W - lv.Scroll.ScrollbarW - 2)
	clickTrackTop := core.InputSnapshot{MouseX: barX, MouseY: int(inner.Y + 12), MouseDown: true, PrevDown: false}
	lv.Update(r, &clickTrackTop)
	if lv.IsAutoScrolling() || !lv.userPaused {
		t.Fatal("expected scrollbar drag/click above thumb to disengage auto-scroll")
	}

	// 3. Keyboard KeyUp disengages auto-scroll.
	lv, r, _ = resetBottom()
	keyUp := core.InputSnapshot{MouseX: 40, MouseY: 40, KeyPressed: core.KeyUp}
	lv.Update(r, &keyUp)
	if lv.IsAutoScrolling() || !lv.userPaused {
		t.Fatal("expected KeyUp to disengage auto-scroll")
	}

	// 4. Keyboard KeyHome disengages auto-scroll and KeyEnd re-engages it.
	lv, r, maxY = resetBottom()
	keyHome := core.InputSnapshot{MouseX: 40, MouseY: 40, KeyPressed: core.KeyHome}
	lv.Update(r, &keyHome)
	if lv.IsAutoScrolling() || !lv.userPaused || lv.Scroll.OffsetY != 0 {
		t.Fatalf("expected KeyHome to pause at 0, got active=%v off=%.1f", lv.IsAutoScrolling(), lv.Scroll.OffsetY)
	}
	keyEnd := core.InputSnapshot{MouseX: 40, MouseY: 40, KeyPressed: core.KeyEnd}
	lv.Update(r, &keyEnd)
	if !lv.IsAutoScrolling() || lv.userPaused || lv.Scroll.OffsetY != maxY {
		t.Fatalf("expected KeyEnd to re-engage at %.1f, got active=%v off=%.1f", maxY, lv.IsAutoScrolling(), lv.Scroll.OffsetY)
	}
}

func TestLogViewSanitizesControlCharacters(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "mke2fs_backspaces",
			in:   "Writing inode tables:    0/1904\b\b\b\b\b\b\b\b\b   1/1904\b\b\b\b\b\b\b\b\bdone",
			want: "Writing inode tables: done",
		},
		{
			name: "backspace_past_start",
			in:   "ab\b\b\b\bXY",
			want: "XY",
		},
		{
			name: "utf8_cyrillic_backspace",
			in:   "Привіт\b!",
			want: "Приві!",
		},
		{
			name: "tabs_four_column_stops",
			in:   "a\tb",
			want: "a   b",
		},
		{
			name: "leading_tab",
			in:   "\tcol",
			want: "    col",
		},
		{
			name: "tab_at_column_four",
			in:   "1234\t5",
			want: "1234    5",
		},
		{
			name: "carriage_return_overwrite",
			in:   "progress 10%\rprogress 50%\rprogress 100%",
			want: "progress 100%",
		},
		{
			name: "carriage_return_short_overwrite",
			in:   "Downloading 1/100\rDone.",
			want: "Done.",
		},
		{
			name: "trailing_crlf_preserved",
			in:   "keep me\r\n",
			want: "keep me",
		},
		{
			name: "strip_misc_control_chars",
			in:   "ok\x00\x07\x1b[32m\x1f!\x7f",
			want: "ok[32m!",
		},
	}

	lv := NewLogView(32)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lv.Clear()
			lv.Append(LogInfo, tc.in)
			var copied string
			in := core.InputSnapshot{ClipboardSet: func(s string) { copied = s }}
			if !lv.CopyAll(&in) {
				t.Fatal("CopyAll returned false")
			}
			wantLine := "[INF] " + tc.want
			if copied != wantLine {
				t.Fatalf("got %q, want %q", copied, wantLine)
			}
			for _, r := range strings.TrimPrefix(copied, "[INF] ") {
				if r < 0x20 || r == 0x7F {
					t.Fatalf("remaining control rune 0x%X in %q", r, copied)
				}
			}
		})
	}

	clean := "plain log message without control chars"
	allocs := testing.AllocsPerRun(200, func() {
		if got := sanitizeLogLine(clean); got != clean {
			t.Fatalf("unexpected sanitize result: %q", got)
		}
	})
	if allocs != 0 {
		t.Fatalf("sanitizeLogLine fast path allocated %.2f times/run, want 0", allocs)
	}
}
