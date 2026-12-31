package widgets

import (
	"strings"
	"testing"
	"time"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestToastLongTextWrapsClampsAndClipsWithinCardBounds(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	th := core.ResolveTheme(nil)
	cases := []struct {
		name     string
		winW     float32
		winH     float32
		title    string
		body     string
		wantTall bool
		wantEll  bool
	}{
		{
			name:     "short_single_line",
			winW:     800,
			winH:     600,
			title:    "Saved",
			body:     "Configuration updated.",
			wantTall: false,
		},
		{
			name:     "long_wrapped_ascii_and_cyrillic",
			winW:     800,
			winH:     600,
			title:    "Повідомлення з дуже довгим заголовком для перевірки перенесення рядків",
			body:     "This description is intentionally much wider than a single toast card so it must wrap cleanly onto multiple lines without ever crossing the right border or covering the countdown bar.",
			wantTall: true,
			wantEll:  true,
		},
		{
			name:     "unbroken_long_token",
			winW:     800,
			winH:     600,
			title:    "Sync failed",
			body:     "https://example.org/artifacts/builds/2026/12/31/very_long_unbroken_identifier_path_without_any_spaces_at_all/output.tar.zst",
			wantTall: true,
		},
		{
			name:     "ten_line_clamp_with_ellipsis",
			winW:     800,
			winH:     600,
			title:    "Error",
			body:     strings.Join([]string{"line one", "line two", "line three", "line four", "line five", "line six", "line seven", "line eight", "line nine", "line ten"}, "\n"),
			wantTall: true,
			wantEll:  true,
		},
		{
			name:     "narrow_viewport",
			winW:     240,
			winH:     400,
			title:    "Narrow viewport notification title",
			body:     "Long message inside a narrow viewport should still wrap and stay strictly clipped inside the card.",
			wantTall: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tm := NewToastManager()
			tm.Push(ToastWarning, tc.title, tc.body, 5*time.Second)
			it := tm.Items[0]
			it.Slide.Snap(0)

			u := render.NewUIBuilder(1.0)
			u.Reset(1.0)
			tm.Draw(u, th, tc.winW, tc.winH)

			cmds := u.Cmds()
			var card core.Rect
			sawCard := false
			var clipStack []core.Rect
			textCount := 0
			for _, cmd := range cmds {
				switch cmd.Kind {
				case render.CmdGlass:
					card = core.Rect{X: cmd.X, Y: cmd.Y, W: cmd.W, H: cmd.H}
					sawCard = true
				case render.CmdClipPush:
					clipStack = append(clipStack, core.Rect{X: cmd.X, Y: cmd.Y, W: cmd.W, H: cmd.H})
				case render.CmdClipPop:
					if len(clipStack) == 0 {
						t.Fatal("unbalanced CmdClipPop")
					}
					clipStack = clipStack[:len(clipStack)-1]
				case render.CmdText:
					textCount++
					if !sawCard {
						t.Fatal("CmdText emitted before CmdGlass card")
					}
					if len(clipStack) == 0 {
						t.Fatal("CmdText emitted without active clip")
					}
					clip := clipStack[len(clipStack)-1]
					if clip.X < card.X+toastTextPadL-0.5 || clip.X+clip.W > card.X+card.W-toastTextPadR+0.5 {
						t.Fatalf("clip horizontal bounds [%.1f, %.1f] exceed card padded bounds [%.1f, %.1f]",
							clip.X, clip.X+clip.W, card.X+toastTextPadL, card.X+card.W-toastTextPadR)
					}
					if clip.Y < card.Y+4 || clip.Y+clip.H > card.Y+card.H-5 {
						t.Fatalf("clip vertical bounds [%.1f, %.1f] overlap card border or countdown bar [%.1f, %.1f]",
							clip.Y, clip.Y+clip.H, card.Y, card.Y+card.H-5)
					}
					if cmd.X < clip.X-0.5 || cmd.X > clip.X+clip.W {
						t.Fatalf("CmdText X=%.1f outside clip [%.1f, %.1f]", cmd.X, clip.X, clip.X+clip.W)
					}
					if cmd.Y < clip.Y-0.5 || cmd.Y > clip.Y+clip.H {
						t.Fatalf("CmdText Y=%.1f outside clip [%.1f, %.1f]", cmd.Y, clip.Y, clip.Y+clip.H)
					}
				}
			}
			if len(clipStack) != 0 {
				t.Fatalf("unbalanced clip stack after Toast draw: depth=%d", len(clipStack))
			}
			if !sawCard || textCount == 0 {
				t.Fatalf("expected card and text commands, got sawCard=%v textCount=%d", sawCard, textCount)
			}

			if tc.wantTall && card.H <= toastMinCardH {
				t.Fatalf("expected expanded card height > %.0f, got %.1f", toastMinCardH, card.H)
			}
			if !tc.wantTall && card.H != toastMinCardH {
				t.Fatalf("expected short card height == %.0f, got %.1f", toastMinCardH, card.H)
			}

			maxTextW := card.W - toastTextPadL - toastTextPadR
			for _, ln := range it.titleLines {
				w, _ := render.MeasureText(ln, core.FontBold, 12, 1.0)
				if w > maxTextW+0.5 {
					t.Errorf("title line %q width %.1f exceeds content width %.1f", ln, w, maxTextW)
				}
			}
			for _, ln := range it.bodyLines {
				w, _ := render.MeasureText(ln, core.FontSans, 11, 1.0)
				if w > maxTextW+0.5 {
					t.Errorf("body line %q width %.1f exceeds content width %.1f", ln, w, maxTextW)
				}
			}
			if tc.wantEll {
				lastBody := ""
				if len(it.bodyLines) > 0 {
					lastBody = it.bodyLines[len(it.bodyLines)-1]
				}
				lastTitle := ""
				if len(it.titleLines) > 0 {
					lastTitle = it.titleLines[len(it.titleLines)-1]
				}
				if !strings.HasSuffix(lastBody, "...") && !strings.HasSuffix(lastTitle, "...") {
					t.Errorf("expected ellipsis clamp on overflowing text (title=%v body=%v)", it.titleLines, it.bodyLines)
				}
			}
		})
	}
}

func TestToastClickDismissWithVariableHeightAndZeroAlloc(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	th := core.ResolveTheme(nil)
	tm := NewToastManager()
	tm.Push(ToastInfo, "First", "Short toast.", 5*time.Second)
	tm.Push(ToastError, "Expanded", "This is a much longer toast description that wraps onto several lines so the hit rect must match the expanded card height.", 5*time.Second)
	for _, it := range tm.Items {
		it.Slide.Snap(0)
	}

	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	tm.DrawWithBottomOffset(u, th, 800, 600, 0)

	// Steady-state draw must perform 0 heap allocations.
	allocs := testing.AllocsPerRun(200, func() {
		u.Reset(1.0)
		tm.DrawWithBottomOffset(u, th, 800, 600, 0)
	})
	if allocs != 0 {
		t.Fatalf("ToastManager.DrawWithBottomOffset allocated %.2f times/run, want 0", allocs)
	}

	// Click near the top of the expanded bottom-most toast (outside a fixed 58px rect).
	expandedH := tm.Items[1].cachedH
	if expandedH <= toastMinCardH {
		t.Fatalf("expected expanded height > %.0f, got %.1f", toastMinCardH, expandedH)
	}
	in := &core.InputSnapshot{
		MouseX:  int(800 - 18 - 40),
		MouseY:  int(600 - 18 - expandedH + 6),
		Clicked: true,
		Scale:   1.0,
	}
	if !tm.UpdateWithBottomOffset(800, 600, 0, in) {
		t.Fatal("expected click inside top area of expanded toast to dismiss it")
	}
	if len(tm.Items) != 1 || tm.Items[0].Title != "First" {
		t.Fatalf("expected only 'First' toast to remain, got %+v", tm.Items)
	}
}
