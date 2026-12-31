package widgets

import (
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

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
	for i := range maxRows {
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
	for i := range maxRows {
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

const (
	toastBaseWidth    = float32(310)
	toastMinCardH     = float32(58)
	toastGap          = float32(8)
	toastTextPadL     = float32(38)
	toastTextPadR     = float32(14)
	toastPadTop       = float32(10)
	toastPadBottom    = float32(12)
	toastTitleLineH   = float32(16)
	toastBodyLineH    = float32(15)
	toastTitleBodyGap = float32(2)
	toastTitleMaxLn   = 2
	toastBodyMaxLn    = 4
)

type ToastItem struct {
	Title       string
	Body        string
	Kind        ToastKind
	CreatedAt   time.Time
	Duration    time.Duration
	Slide       core.Spring
	cachedScale float32
	cachedTextW float32
	cachedTitle string
	cachedBody  string
	titleLines  []string
	bodyLines   []string
	cachedH     float32
}

func wrapClampedLines(s string, fontID core.FontID, pxSize int, maxW, scale float32, maxLines int) []string {
	if s == "" || maxLines <= 0 {
		return nil
	}
	if maxW < 10 {
		maxW = 10
	}
	if scale <= 0.1 {
		scale = 1.0
	}
	norm := strings.ReplaceAll(s, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	var lines []string
	remaining := norm
	for remaining != "" && len(lines) < maxLines {
		para, rest, _ := strings.Cut(remaining, "\n")
		remaining = rest
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		for para != "" && len(lines) < maxLines {
			if len(lines) == maxLines-1 {
				more := strings.TrimSpace(remaining) != ""
				w, _ := render.MeasureText(para, fontID, pxSize, scale)
				if w > maxW {
					lines = append(lines, TruncateText(para, fontID, pxSize, maxW, scale))
				} else if more {
					lines = append(lines, TruncateText(para+"...", fontID, pxSize, maxW, scale))
				} else {
					lines = append(lines, para)
				}
				para = ""
				break
			}
			w, _ := render.MeasureText(para, fontID, pxSize, scale)
			if w <= maxW {
				lines = append(lines, para)
				para = ""
				break
			}
			// Find longest UTF-8 rune boundary prefix fitting within maxW.
			runeEnds := make([]int, 0, len(para))
			for idx := range para {
				if idx > 0 {
					runeEnds = append(runeEnds, idx)
				}
			}
			runeEnds = append(runeEnds, len(para))
			lo, hi := 0, len(runeEnds)-1
			bestIdx := 0
			for lo <= hi {
				mid := (lo + hi) / 2
				cw, _ := render.MeasureText(para[:runeEnds[mid]], fontID, pxSize, scale)
				if cw <= maxW {
					bestIdx = mid
					lo = mid + 1
				} else {
					hi = mid - 1
				}
			}
			splitAt := runeEnds[bestIdx]
			if splitAt <= 0 {
				_, sz := utf8.DecodeRuneInString(para)
				splitAt = max(sz, 1)
			}
			// Prefer breaking at the last whitespace within the fitting prefix.
			ws := -1
			for i := splitAt - 1; i > 0; i-- {
				if para[i] == ' ' || para[i] == '\t' {
					ws = i
					break
				}
			}
			if ws > 0 {
				line := strings.TrimRight(para[:ws], " \t")
				para = strings.TrimLeft(para[ws:], " \t")
				lines = append(lines, line)
			} else {
				lines = append(lines, para[:splitAt])
				para = strings.TrimLeft(para[splitAt:], " \t")
			}
		}
	}
	return lines
}

func (it *ToastItem) ensureLayout(textW, scale float32) float32 {
	if scale <= 0.1 {
		scale = 1.0
	}
	if textW < 10 {
		textW = 10
	}
	if it.cachedH > 0 && it.cachedTextW == textW && it.cachedScale == scale && it.cachedTitle == it.Title && it.cachedBody == it.Body {
		return it.cachedH
	}
	it.titleLines = wrapClampedLines(it.Title, core.FontBold, 12, textW, scale, toastTitleMaxLn)
	it.bodyLines = wrapClampedLines(it.Body, core.FontSans, 11, textW, scale, toastBodyMaxLn)
	it.cachedTitle = it.Title
	it.cachedBody = it.Body
	it.cachedTextW = textW
	it.cachedScale = scale

	h := toastPadTop + float32(len(it.titleLines))*toastTitleLineH + float32(len(it.bodyLines))*toastBodyLineH + toastPadBottom
	if len(it.titleLines) > 0 && len(it.bodyLines) > 0 {
		h += toastTitleBodyGap
	}
	if h < toastMinCardH {
		h = toastMinCardH
	}
	it.cachedH = h
	return h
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

func (tm *ToastManager) toastWidth(winW float32) float32 {
	tw := toastBaseWidth
	if winW > 0 && winW-36 < tw {
		tw = max(winW-36, 120)
	}
	return tw
}

func (tm *ToastManager) toastLayout(winW, winH, bottomOffset float32) (tw, cardH, startY, stepY float32) {
	tw = tm.toastWidth(winW)
	cardH = toastMinCardH
	startY = winH - 18 - bottomOffset - cardH
	stepY = -(cardH + toastGap)
	// When bottom offset pushes the first toast under the CSD WindowBar, stack from top-right downward.
	if startY < 48 {
		startY = 52
		stepY = cardH + toastGap
	}
	return tw, cardH, startY, stepY
}

func (tm *ToastManager) Update(winW, winH float32, in *core.InputSnapshot) bool {
	return tm.UpdateWithBottomOffset(winW, winH, 0, in)
}

func (tm *ToastManager) UpdateWithBottomOffset(winW, winH, bottomOffset float32, in *core.InputSnapshot) bool {
	if len(tm.Items) == 0 || in == nil || !in.Clicked {
		return false
	}
	tw, _, baseStartY, _ := tm.toastLayout(winW, winH, bottomOffset)
	textW := max(tw-toastTextPadL-toastTextPadR, 10)
	scale := in.EffectiveScale()
	bottomUp := baseStartY >= 48
	edge := winH - 18 - bottomOffset
	if !bottomUp {
		edge = 52
	}
	for i := range slices.Backward(tm.Items) {
		it := tm.Items[i]
		cardH := it.ensureLayout(textW, scale)
		var y float32
		if bottomUp {
			y = edge - cardH
			edge = y - toastGap
		} else {
			y = edge
			edge = y + cardH + toastGap
		}
		r := core.Rect{X: winW - 18 - tw, Y: y, W: tw, H: cardH}
		if r.Contains(float32(in.MouseX), float32(in.MouseY)) {
			tm.Items = append(tm.Items[:i], tm.Items[i+1:]...)
			return true
		}
	}
	return false
}

func (tm *ToastManager) Draw(u *render.UIBuilder, th *core.ThemePalette, winW, winH float32) {
	tm.DrawWithBottomOffset(u, th, winW, winH, 0)
}

func (tm *ToastManager) DrawWithBottomOffset(u *render.UIBuilder, th *core.ThemePalette, winW, winH, bottomOffset float32) {
	if len(tm.Items) == 0 || u == nil {
		return
	}
	th = core.ResolveTheme(th)
	tw, _, baseStartY, _ := tm.toastLayout(winW, winH, bottomOffset)
	textW := max(tw-toastTextPadL-toastTextPadR, 10)
	scale := u.Scale
	if scale <= 0.1 {
		scale = 1.0
	}
	bottomUp := baseStartY >= 48
	edge := winH - 18 - bottomOffset
	if !bottomUp {
		edge = 52
	}
	now := time.Now()

	for _, it := range slices.Backward(tm.Items) {
		cardH := it.ensureLayout(textW, scale)
		var y float32
		if bottomUp {
			y = edge - cardH
			edge = y - toastGap
		} else {
			y = edge
			edge = y + cardH + toastGap
		}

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
		u.PushClip(x+toastTextPadL, y+8, textW, max(cardH-16, 4))
		ty := y + toastPadTop
		for _, ln := range it.titleLines {
			u.Text(x+toastTextPadL, ty, core.FontBold, 12, th.TextPrimary, ln)
			ty += toastTitleLineH
		}
		if len(it.titleLines) > 0 && len(it.bodyLines) > 0 {
			ty += toastTitleBodyGap
		}
		for _, ln := range it.bodyLines {
			u.Text(x+toastTextPadL, ty, core.FontSans, 11, th.TextMuted, ln)
			ty += toastBodyLineH
		}
		u.PopClip()

		// Countdown progress bar at bottom
		rem := 1.0 - float32(now.Sub(it.CreatedAt).Seconds()/it.Duration.Seconds())
		if rem < 0 {
			rem = 0
		}
		if rem > 1 {
			rem = 1
		}
		u.Rect(x+8, y+cardH-5, (tw-16)*rem, 2.5, col, col, 0, 1.25, 0)
	}
}

// Lightweight Per-Frame Allocation Profiler
