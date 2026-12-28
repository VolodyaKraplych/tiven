package widgets

import (
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// TextInput Widget (UTF-8 / Cyrillic, Word Selection, Double-Click, Native Clipboard)

type TextInput struct {
	Password      bool
	ShowPassword  bool
	Runes         []rune
	Placeholder   string
	Focused       bool
	Cursor        int
	SelAnchor     int
	ScrollX       float32
	FontSize      int
	FontID        core.FontID
	dragging      bool
	blinkEpoch    time.Time
	preeditText   string
	cachedDisp    string
	cachedDirty   bool
	cachedMask    bool
	lastClickTime time.Time
	lastClickX    int
}

func NewTextInput(placeholder string, fontSize int) *TextInput {
	return &TextInput{
		Placeholder: placeholder,
		FontSize:    fontSize,
		FontID:      core.FontSans,
		blinkEpoch:  time.Now(),
	}
}

func (ti *TextInput) Value() string {
	return string(ti.Runes)
}

func (ti *TextInput) SetValue(s string) {
	ti.Runes = []rune(s)
	ti.Cursor = len(ti.Runes)
	ti.SelAnchor = ti.Cursor
	ti.ScrollX = 0
	ti.cachedDirty = true
}

func (ti *TextInput) hasSelection() bool {
	return ti.SelAnchor != ti.Cursor
}

func (ti *TextInput) selRange() (int, int) {
	if ti.Cursor < ti.SelAnchor {
		return ti.Cursor, ti.SelAnchor
	}
	return ti.SelAnchor, ti.Cursor
}

func (ti *TextInput) deleteSelection() bool {
	if !ti.hasSelection() {
		return false
	}
	a, b := ti.selRange()
	ti.Runes = append(ti.Runes[:a], ti.Runes[b:]...)
	ti.Cursor = a
	ti.SelAnchor = a
	return true
}

func (ti *TextInput) displayRunes() []rune {
	if !ti.Password || ti.ShowPassword {
		return ti.Runes
	}
	out := make([]rune, len(ti.Runes))
	for i := range out {
		out[i] = '•'
	}
	return out
}

func (ti *TextInput) EyeRect(r core.Rect) core.Rect {
	return core.Rect{X: r.X + r.W - 32, Y: r.Y + (r.H-24)*0.5, W: 24, H: 24}
}

func (ti *TextInput) runeX(idx int, scale float32) float32 {
	if idx <= 0 {
		return 0
	}
	dr := ti.displayRunes()
	if idx > len(dr) {
		idx = len(dr)
	}
	w, _ := render.MeasureText(string(dr[:idx]), ti.FontID, ti.FontSize, scale)
	return w
}

func (ti *TextInput) hitRuneIndex(localX float32, scale float32) int {
	if len(ti.Runes) == 0 || localX <= 0 {
		return 0
	}
	bestIdx := 0
	bestDist := float32(math.Abs(float64(localX)))
	for i := 1; i <= len(ti.Runes); i++ {
		rx := ti.runeX(i, scale)
		d := float32(math.Abs(float64(localX - rx)))
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	return bestIdx
}

func (ti *TextInput) insertSanitized(s string) bool {
	var added []rune
	for _, rn := range s {
		if rn == '\n' || rn == '\r' || rn == '\t' {
			added = append(added, ' ')
		} else if rn >= 0x20 && rn != 0x7F && utf8.ValidRune(rn) {
			added = append(added, rn)
		}
	}
	if len(added) == 0 {
		return false
	}
	ti.deleteSelection()
	tail := append([]rune{}, ti.Runes[ti.Cursor:]...)
	ti.Runes = append(ti.Runes[:ti.Cursor], added...)
	ti.Runes = append(ti.Runes, tail...)
	ti.Cursor += len(added)
	ti.SelAnchor = ti.Cursor
	return true
}

// CaretRect returns the logical caret rectangle for OS IME positioning.
func (ti *TextInput) CaretRect(r core.Rect, scale float32) core.Rect {
	padL := float32(12)
	cx := r.X + padL - ti.ScrollX + ti.runeX(ti.Cursor, scale)
	return core.Rect{X: cx, Y: r.Y + 4, W: 2, H: max(r.H-8, 12)}
}

func (ti *TextInput) Update(r core.Rect, in *core.InputSnapshot) (changed bool, redraw bool) {
	scale := in.EffectiveScale()
	inside := r.Contains(float32(in.MouseX), float32(in.MouseY))
	padL := float32(12)

	if ti.Password && in.Clicked && ti.EyeRect(r).Contains(float32(in.MouseX), float32(in.MouseY)) {
		ti.ShowPassword = !ti.ShowPassword
		return false, true
	}
	pressed := in.JustPressed() || (in.Clicked && !in.PrevDown)
	if pressed {
		if ti.Password && ti.EyeRect(r).Contains(float32(in.MouseX), float32(in.MouseY)) {
			return false, true
		}
		if inside {
			if !ti.Focused {
				ti.Focused = true
				redraw = true
			}
			localX := float32(in.MouseX) - (r.X + padL) + ti.ScrollX
			idx := ti.hitRuneIndex(localX, scale)

			now := time.Now()
			isDouble := now.Sub(ti.lastClickTime) < 350*time.Millisecond && math.Abs(float64(in.MouseX-ti.lastClickX)) <= 6
			ti.lastClickTime = now
			ti.lastClickX = in.MouseX

			if isDouble && len(ti.Runes) > 0 {
				a, b := wordRangeAt(ti.Runes, idx)
				ti.SelAnchor = a
				ti.Cursor = b
				ti.dragging = false
			} else {
				ti.Cursor = idx
				if (in.Mods & core.ModShift) == 0 {
					ti.SelAnchor = idx
				}
				ti.dragging = in.MouseDown
			}
			ti.blinkEpoch = now
			redraw = true
		} else if ti.Focused {
			ti.Focused = false
			ti.SelAnchor = ti.Cursor
			ti.dragging = false
			redraw = true
		}
	}

	if ti.dragging {
		if in.MouseDown {
			localX := float32(in.MouseX) - (r.X + padL) + ti.ScrollX
			idx := ti.hitRuneIndex(localX, scale)
			if idx != ti.Cursor {
				ti.Cursor = idx
				ti.blinkEpoch = time.Now()
				redraw = true
			}
		} else {
			ti.dragging = false
		}
	}

	if !ti.Focused {
		if ti.SelAnchor != ti.Cursor {
			ti.SelAnchor = ti.Cursor
			redraw = true
		}
		ti.dragging = false
		ti.preeditText = ""
		return false, redraw
	}
	if ti.preeditText != in.PreeditUTF8 {
		ti.preeditText = in.PreeditUTF8
		redraw = true
	}

	shift := (in.Mods & core.ModShift) != 0
	ctrl := (in.Mods & core.ModCtrl) != 0

	switch in.KeyPressed {
	case core.KeyEsc:
		ti.Focused = false
		ti.SelAnchor = ti.Cursor
		return false, true
	case core.KeyBackspace:
		if ti.deleteSelection() {
			changed, redraw = true, true
		} else if ti.Cursor > 0 {
			if ctrl {
				prev := prevWordIndex(ti.Runes, ti.Cursor)
				ti.Runes = append(ti.Runes[:prev], ti.Runes[ti.Cursor:]...)
				ti.Cursor = prev
				ti.SelAnchor = prev
			} else {
				ti.Runes = append(ti.Runes[:ti.Cursor-1], ti.Runes[ti.Cursor:]...)
				ti.Cursor--
				ti.SelAnchor = ti.Cursor
			}
			changed, redraw = true, true
		}
	case core.KeyDelete:
		if ti.deleteSelection() {
			changed, redraw = true, true
		} else if ti.Cursor < len(ti.Runes) {
			if ctrl {
				nxt := nextWordIndex(ti.Runes, ti.Cursor)
				ti.Runes = append(ti.Runes[:ti.Cursor], ti.Runes[nxt:]...)
			} else {
				ti.Runes = append(ti.Runes[:ti.Cursor], ti.Runes[ti.Cursor+1:]...)
			}
			changed, redraw = true, true
		}
	case core.KeyLeft:
		if ctrl {
			ti.Cursor = prevWordIndex(ti.Runes, ti.Cursor)
		} else if ti.Cursor > 0 {
			ti.Cursor--
		}
		if !shift {
			ti.SelAnchor = ti.Cursor
		}
		redraw = true
	case core.KeyRight:
		if ctrl {
			ti.Cursor = nextWordIndex(ti.Runes, ti.Cursor)
		} else if ti.Cursor < len(ti.Runes) {
			ti.Cursor++
		}
		if !shift {
			ti.SelAnchor = ti.Cursor
		}
		redraw = true
	case core.KeyHome:
		ti.Cursor = 0
		if !shift {
			ti.SelAnchor = 0
		}
		redraw = true
	case core.KeyEnd:
		ti.Cursor = len(ti.Runes)
		if !shift {
			ti.SelAnchor = ti.Cursor
		}
		redraw = true
	case 'A', 'a':
		if ctrl {
			ti.SelAnchor = 0
			ti.Cursor = len(ti.Runes)
			redraw = true
		}
	case 'C', 'c':
		if ctrl && in.ClipboardSet != nil {
			if ti.hasSelection() {
				a, b := ti.selRange()
				in.ClipboardSet(string(ti.Runes[a:b]))
			} else if len(ti.Runes) > 0 {
				in.ClipboardSet(string(ti.Runes))
			}
		}
	case 'X', 'x':
		if ctrl && in.ClipboardSet != nil {
			if ti.hasSelection() {
				a, b := ti.selRange()
				in.ClipboardSet(string(ti.Runes[a:b]))
				ti.deleteSelection()
				changed, redraw = true, true
			} else if len(ti.Runes) > 0 {
				in.ClipboardSet(string(ti.Runes))
				ti.Runes = ti.Runes[:0]
				ti.Cursor = 0
				ti.SelAnchor = 0
				changed, redraw = true, true
			}
		}
	case 'V', 'v':
		if ctrl && in.ClipboardGet != nil {
			clip := strings.TrimRight(in.ClipboardGet(), "\r\n")
			if ti.insertSanitized(clip) {
				changed, redraw = true, true
			}
		}
	}

	if len(in.TextUTF8) > 0 && !ctrl {
		if ti.insertSanitized(in.TextUTF8) {
			changed, redraw = true, true
		}
	}

	if redraw {
		ti.blinkEpoch = time.Now()
		innerW := r.W - 24
		cx := ti.runeX(ti.Cursor, scale)
		if cx-ti.ScrollX > innerW-4 {
			ti.ScrollX = cx - innerW + 8
		}
		if cx-ti.ScrollX < 0 {
			ti.ScrollX = cx
		}
		if ti.ScrollX < 0 {
			ti.ScrollX = 0
		}
	}
	if changed {
		ti.cachedDirty = true
	}
	return changed, redraw
}

func (ti *TextInput) displayString() string {
	mask := ti.Password && !ti.ShowPassword
	if ti.cachedDirty || ti.cachedMask != mask || (len(ti.Runes) > 0 && len(ti.cachedDisp) == 0) {
		ti.cachedDisp = string(ti.displayRunes())
		ti.cachedMask = mask
		ti.cachedDirty = false
	}
	return ti.cachedDisp
}

func (ti *TextInput) Draw(u *render.UIBuilder, pal *core.ThemePalette, r core.Rect, accent uint32) {
	pal = core.ResolveTheme(pal)
	if accent == 0 {
		accent = pal.Accent
	}
	bg := pal.Sunken
	bdr := pal.InputBorder
	bw := float32(1.0)
	if ti.Focused {
		bdr = accent
		bw = 1.5
	}
	u.Rect(r.X, r.Y, r.W, r.H, bg, 0, bdr, 6, bw)

	padL := float32(12)
	padR := float32(12)
	if ti.Password {
		padR = 36
	}
	clipX := r.X + padL - 2
	clipW := r.W - padL - padR + 2
	if clipW < 10 {
		clipW = 10
	}
	u.PushClip(clipX, r.Y+2, clipW, r.H-4)

	textX := r.X + padL - ti.ScrollX
	_, th := render.MeasureText("AgЇ", ti.FontID, ti.FontSize, u.Scale)
	textY := r.Y + (r.H-th)*0.5

	if len(ti.Runes) == 0 {
		ph := TruncateText(ti.Placeholder, ti.FontID, ti.FontSize, clipW-4, u.Scale)
		u.Text(r.X+padL, textY, ti.FontID, ti.FontSize, pal.InputPlace, ph)
	} else {
		if ti.Focused && ti.hasSelection() {
			a, b := ti.selRange()
			sx0 := textX + ti.runeX(a, u.Scale)
			sx1 := textX + ti.runeX(b, u.Scale)
			u.Rect(sx0, r.Y+6, sx1-sx0, r.H-12, core.WithAlpha(accent, 96), 0, 0, 3, 0)
		}
		u.Text(textX, textY, ti.FontID, ti.FontSize, pal.TextPrimary, ti.displayString())
	}

	if ti.Focused {
		cx := textX + ti.runeX(ti.Cursor, u.Scale)
		if ti.preeditText != "" {
			pw, _ := render.MeasureText(ti.preeditText, ti.FontID, ti.FontSize, u.Scale)
			u.Rect(cx, r.Y+5, pw, r.H-10, pal.Elevated, pal.Elevated, 0, 2, 0)
			u.Text(cx, textY, ti.FontID, ti.FontSize, pal.TextPrimary, ti.preeditText)
			u.Line(cx, textY+th+1, cx+pw, textY+th+1, 1.5, accent)
			cx += pw
		}
		blinkPhase := int(time.Since(ti.blinkEpoch).Milliseconds()/530) % 2
		if blinkPhase == 0 {
			u.Rect(cx, r.Y+8, 2, r.H-16, accent, 0, 0, 1, 0)
		}
	}

	u.PopClip()
	if ti.Password {
		er := ti.EyeRect(r)
		icName := "eye"
		if ti.ShowPassword {
			icName = "eye-off"
		}
		render.DrawIcon(u, icName, er.X+4, er.Y+4, 16, pal.TextMuted)
	}
}
