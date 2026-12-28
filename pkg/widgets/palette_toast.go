package widgets

import (
	"math"
	"slices"
	"strings"
	"time"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/i18n"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// Command Palette (Ctrl+K), Stacked Toast Notifications & 0-Alloc Profiler

type PaletteCommand struct {
	ID       string
	Label    string
	Category string
	Shortcut string
	Action   func()
}

type CommandPalette struct {
	Open     bool
	Input    *TextInput
	Commands []PaletteCommand
	filtered []int
	Selected int
	hoverIdx int
	I18n     *i18n.Bundle
	anim     core.Spring
}

func NewCommandPalette(cmds []PaletteCommand) *CommandPalette {
	in := NewTextInput(i18n.DefaultBundle().T("palette.placeholder"), 13)
	cp := &CommandPalette{
		Input:    in,
		Commands: cmds,
		filtered: make([]int, 0, len(cmds)),
		hoverIdx: -1,
		anim:     core.NewSpring(0, 420, 32),
	}
	cp.refilter()
	return cp
}

func (cp *CommandPalette) Show() {
	cp.Open = true
	cp.Input.SetValue("")
	cp.Input.Focused = true
	cp.Selected = 0
	cp.hoverIdx = -1
	cp.refilter()
	cp.anim.Snap(0)
	cp.anim.Target = 1
}

func (cp *CommandPalette) Close() {
	cp.Open = false
	cp.Input.Focused = false
	cp.anim.Target = 0
}

func (cp *CommandPalette) refilter() {
	q := strings.ToLower(strings.TrimSpace(cp.Input.Value()))
	cp.filtered = cp.filtered[:0]
	for i, c := range cp.Commands {
		if q == "" ||
			strings.Contains(strings.ToLower(c.Label), q) ||
			strings.Contains(strings.ToLower(c.Category), q) ||
			strings.Contains(strings.ToLower(c.Shortcut), q) {
			cp.filtered = append(cp.filtered, i)
		}
	}
	if cp.Selected >= len(cp.filtered) {
		cp.Selected = 0
	}
}

func (cp *CommandPalette) StepAnim(dt float32) bool {
	return cp.anim.Step(dt)
}

func (cp *CommandPalette) panelRect(winW, winH float32) core.Rect {
	pw := float32(540)
	if pw > winW-48 {
		pw = winW - 48
	}
	vis := min(len(cp.filtered), 8)
	if vis < 1 {
		vis = 1
	}
	ph := float32(68) + float32(vis)*36 + 14
	px := (winW - pw) * 0.5
	py := float32(84) + (1.0-cp.anim.Pos)*(-14.0)
	if py+ph > winH-24 {
		py = float32(math.Max(24, float64(winH-ph-24)))
	}
	return core.Rect{X: px, Y: py, W: pw, H: ph}
}

func (cp *CommandPalette) Update(winW, winH float32, in *core.InputSnapshot) (consumed bool, redraw bool) {
	if !cp.Open {
		return false, false
	}
	if in.KeyPressed == core.KeyEsc {
		cp.Close()
		return true, true
	}
	if in.KeyPressed == core.KeyDown && len(cp.filtered) > 0 {
		cp.Selected = (cp.Selected + 1) % len(cp.filtered)
		return true, true
	}
	if in.KeyPressed == core.KeyUp && len(cp.filtered) > 0 {
		cp.Selected = (cp.Selected - 1 + len(cp.filtered)) % len(cp.filtered)
		return true, true
	}
	if in.KeyPressed == core.KeyEnter && len(cp.filtered) > 0 {
		cmd := cp.Commands[cp.filtered[cp.Selected]]
		cp.Close()
		if cmd.Action != nil {
			cmd.Action()
		}
		return true, true
	}

	pr := cp.panelRect(winW, winH)
	if in.Clicked && !pr.Contains(float32(in.MouseX), float32(in.MouseY)) {
		cp.Close()
		return true, true
	}

	inR := core.Rect{X: pr.X + 12, Y: pr.Y + 12, W: pr.W - 24, H: 36}
	cp.Input.Focused = true
	if ch, rd := cp.Input.Update(inR, in); ch || rd {
		if ch {
			cp.refilter()
		}
		redraw = true
	}

	// Row hover & click
	y := pr.Y + 58
	newHover := -1
	maxRows := min(len(cp.filtered), 8)
	for i := 0; i < maxRows; i++ {
		rr := core.Rect{X: pr.X + 10, Y: y, W: pr.W - 20, H: 34}
		if rr.Contains(float32(in.MouseX), float32(in.MouseY)) {
			newHover = i
			if in.Clicked {
				cmd := cp.Commands[cp.filtered[i]]
				cp.Close()
				if cmd.Action != nil {
					cmd.Action()
				}
				return true, true
			}
		}
		y += 36
	}
	if newHover != cp.hoverIdx {
		cp.hoverIdx = newHover
		redraw = true
	}
	return true, redraw
}

func (cp *CommandPalette) Draw(u *render.UIBuilder, th *core.ThemePalette, winW, winH float32, accent uint32) {
	if !cp.Open {
		return
	}
	th = core.ResolveTheme(th)
	loc := i18n.Resolve(cp.I18n)
	cp.Input.Placeholder = loc.T("palette.placeholder")
	// Backdrop dim
	u.Rect(0, 0, winW, winH, th.OverlayScrim, th.OverlayScrim, 0, 0, 0)

	pr := cp.panelRect(winW, winH)
	// Floating frosted glass CommandPalette
	u.Shadow(pr.X, pr.Y+6, pr.W, pr.H, 10, 18, th.ShadowColor)
	u.Glass(pr.X, pr.Y, pr.W, pr.H, th.GlassTint, th.GlassSheen, th.GlassBorder, 10, 1.0)

	// Search bar
	inR := core.Rect{X: pr.X + 12, Y: pr.Y + 12, W: pr.W - 24, H: 36}
	cp.Input.Draw(u, th, inR, accent)
	u.Rect(pr.X+1, pr.Y+54, pr.W-2, 1, th.BorderSub, 0, 0, 0, 0)

	if len(cp.filtered) == 0 {
		u.TextCentered(pr.X, pr.Y+60, pr.W, 34, core.FontSans, 12, th.TextMuted, loc.T("palette.empty"))
		return
	}

	tint := th.SelectionBg
	if th.IsLight {
		tint = core.WithAlpha(accent, 34)
	}
	y := pr.Y + 58
	maxRows := min(len(cp.filtered), 8)
	for i := 0; i < maxRows; i++ {
		cmd := cp.Commands[cp.filtered[i]]
		rr := core.Rect{X: pr.X + 10, Y: y, W: pr.W - 20, H: 34}
		sel := i == cp.Selected
		if sel {
			u.Rect(rr.X, rr.Y, rr.W, rr.H, tint, tint, core.WithAlpha(accent, 136), 6, 1.0)
			u.Rect(rr.X+1, rr.Y+5, 3, rr.H-10, accent, accent, 0, 1.5, 0)
		} else if i == cp.hoverIdx {
			u.Rect(rr.X, rr.Y, rr.W, rr.H, th.RowHover1, 0, 0, 6, 0)
		}

		// Category chip
		cw, _ := render.MeasureText(cmd.Category, core.FontMono, 10, u.Scale)
		chipW := cw + 12
		u.Rect(rr.X+10, rr.Y+8, chipW, 18, th.ChipBg, th.ChipBg, th.ChipBorder, 4, 1.0)
		u.TextCentered(rr.X+10, rr.Y+8, chipW, 18, core.FontMono, 10, th.TextMuted, cmd.Category)

		// Label
		u.Text(rr.X+10+chipW+10, rr.Y+9, core.FontSans, 12, th.TextPrimary, cmd.Label)

		// Shortcut badge
		if cmd.Shortcut != "" {
			sw, _ := render.MeasureText(cmd.Shortcut, core.FontMono, 10, u.Scale)
			badgeW := sw + 12
			u.Rect(rr.X+rr.W-badgeW-8, rr.Y+8, badgeW, 18, th.SurfaceSub, th.SurfaceSub, th.Border, 4, 1.0)
			u.TextCentered(rr.X+rr.W-badgeW-8, rr.Y+8, badgeW, 18, core.FontMono, 10, th.TextSecondary, cmd.Shortcut)
		}
		y += 36
	}
}

// Stacked Toast Notifications

type ToastKind int

const (
	ToastInfo ToastKind = iota
	ToastSuccess
	ToastWarning
	ToastError
)

type ToastItem struct {
	Title     string
	Body      string
	Kind      ToastKind
	CreatedAt time.Time
	Duration  time.Duration
	Slide     core.Spring
}

type ToastManager struct {
	Items []*ToastItem
}

func NewToastManager() *ToastManager {
	return &ToastManager{Items: make([]*ToastItem, 0, 6)}
}

func (tm *ToastManager) Push(kind ToastKind, title, body string, dur time.Duration) {
	if dur <= 0 {
		dur = 3500 * time.Millisecond
	}
	t := &ToastItem{
		Title:     title,
		Body:      body,
		Kind:      kind,
		CreatedAt: time.Now(),
		Duration:  dur,
		Slide:     core.NewSpring(1.0, 340, 28),
	}
	t.Slide.Target = 0.0
	tm.Items = append(tm.Items, t)
	if len(tm.Items) > 4 {
		tm.Items = tm.Items[len(tm.Items)-4:]
	}
}

func (tm *ToastManager) HasActive() bool {
	return len(tm.Items) > 0
}

func (tm *ToastManager) StepAnim(dt float32) bool {
	if len(tm.Items) == 0 {
		return false
	}
	now := time.Now()
	kept := tm.Items[:0]
	for _, it := range tm.Items {
		if now.Sub(it.CreatedAt) < it.Duration {
			it.Slide.Step(dt)
			kept = append(kept, it)
		}
	}
	tm.Items = kept
	return len(tm.Items) > 0
}

func (tm *ToastManager) toastLayout(winW, winH, bottomOffset float32) (tw, cardH, startY, stepY float32) {
	tw = 310
	cardH = 58
	startY = winH - 18 - bottomOffset - cardH
	stepY = -(cardH + 8)
	// When bottom offset pushes the first toast under the CSD WindowBar, stack from top-right downward.
	if startY < 48 {
		startY = 52
		stepY = cardH + 8
	}
	return tw, cardH, startY, stepY
}

func (tm *ToastManager) Update(winW, winH float32, in *core.InputSnapshot) bool {
	return tm.UpdateWithBottomOffset(winW, winH, 0, in)
}

func (tm *ToastManager) UpdateWithBottomOffset(winW, winH, bottomOffset float32, in *core.InputSnapshot) bool {
	if len(tm.Items) == 0 || !in.Clicked {
		return false
	}
	tw, cardH, y, stepY := tm.toastLayout(winW, winH, bottomOffset)
	for i := range slices.Backward(tm.Items) {
		r := core.Rect{X: winW - 18 - tw, Y: y, W: tw, H: cardH}
		if r.Contains(float32(in.MouseX), float32(in.MouseY)) {
			tm.Items = append(tm.Items[:i], tm.Items[i+1:]...)
			return true
		}
		y += stepY
	}
	return false
}

func (tm *ToastManager) Draw(u *render.UIBuilder, th *core.ThemePalette, winW, winH float32) {
	tm.DrawWithBottomOffset(u, th, winW, winH, 0)
}

func (tm *ToastManager) DrawWithBottomOffset(u *render.UIBuilder, th *core.ThemePalette, winW, winH, bottomOffset float32) {
	if len(tm.Items) == 0 {
		return
	}
	th = core.ResolveTheme(th)
	tw, cardH, y, stepY := tm.toastLayout(winW, winH, bottomOffset)
	now := time.Now()

	for _, it := range slices.Backward(tm.Items) {

		var col uint32
		var iconName string
		switch it.Kind {
		case ToastSuccess:
			col = th.Success
			iconName = "check"
		case ToastWarning:
			col = th.Warning
			iconName = "alert"
		case ToastError:
			col = th.Danger
			iconName = "x"
		default:
			col = th.Info
			iconName = "alert"
		}

		x := (winW - 18 - tw) + it.Slide.Pos*(tw+24)
		u.Shadow(x, y+4, tw, cardH, 10, 14, th.ShadowColor)
		u.Glass(x, y, tw, cardH, th.GlassTint, th.GlassSheen, core.WithAlpha(col, 136), 10, 1.0)
		u.Rect(x+1, y+6, 3, cardH-12, col, col, 0, 1.5, 0)

		render.DrawIcon(u, iconName, x+14, y+14, 16, col)
		u.Text(x+38, y+10, core.FontBold, 12, th.TextPrimary, it.Title)
		u.Text(x+38, y+28, core.FontSans, 11, th.TextMuted, it.Body)

		// Countdown progress bar at bottom
		rem := 1.0 - float32(now.Sub(it.CreatedAt).Seconds()/it.Duration.Seconds())
		if rem < 0 {
			rem = 0
		}
		if rem > 1 {
			rem = 1
		}
		u.Rect(x+8, y+cardH-5, (tw-16)*rem, 2.5, col, col, 0, 1.25, 0)

		y += stepY
	}
}

// Lightweight Per-Frame Allocation Profiler
