package widgets

import (
	"math"
	"slices"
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
	focusID       string
	history       textUndoHistory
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

// FocusID returns a stable per-widget focus identifier.
func (ti *TextInput) FocusID() string {
	if ti == nil {
		return ""
	}
	if ti.focusID == "" {
		ti.focusID = allocTextFocusID("ti#")
	}
	return ti.focusID
}

// Focus activates text editing on ti, placing the caret at the end of existing text
// and resetting the cursor blink timer.
func (ti *TextInput) Focus() {
	if ti == nil {
		return
	}
	ti.Focused = true
	ti.Cursor = len(ti.Runes)
	ti.SelAnchor = ti.Cursor
	ti.dragging = false
	ti.blinkEpoch = time.Now()
	ti.history.breakCoalesce()
}

// EnsureCursorVisible adjusts horizontal scroll so the caret stays inside r.
func (ti *TextInput) EnsureCursorVisible(r core.Rect, scale float32) {
	if ti == nil {
		return
	}
	if scale <= 0.1 {
		scale = 1.0
	}
	ti.clampSelection()
	padL := float32(12)
	padR := float32(12)
	if ti.Password {
		padR = 36
	}
	innerW := r.W - padL - padR
	if innerW < 10 {
		innerW = 10
	}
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

// NextBlinkMs returns milliseconds until the next caret blink toggle, or 0 if unfocused.
func (ti *TextInput) NextBlinkMs() int {
	if ti == nil || !ti.Focused {
		return 0
	}
	if ti.blinkEpoch.IsZero() {
		ti.blinkEpoch = time.Now()
	}
	rem := 530 - int(time.Since(ti.blinkEpoch).Milliseconds()%530)
	if rem < 16 {
		return 16
	}
	return rem
}

func (ti *TextInput) SetValue(s string) {
	ti.Runes = []rune(s)
	ti.Cursor = len(ti.Runes)
	ti.SelAnchor = ti.Cursor
	ti.ScrollX = 0
	ti.cachedDirty = true
	ti.history.clear()
}

func (ti *TextInput) clampSelection() {
	n := len(ti.Runes)
	ti.Cursor = clampTextPos(ti.Cursor, n)
	ti.SelAnchor = clampTextPos(ti.SelAnchor, n)
}

func (ti *TextInput) ClearHistory() {
	if ti == nil {
		return
	}
	ti.history.clear()
}

func (ti *TextInput) CanUndo() bool {
	if ti == nil {
		return false
	}
	if ti.Password {
		ti.history.clear()
		return false
	}
	return ti.history.canUndo()
}

func (ti *TextInput) CanRedo() bool {
	if ti == nil {
		return false
	}
	if ti.Password {
		ti.history.clear()
		return false
	}
	return ti.history.canRedo()
}

func (ti *TextInput) Undo() bool {
	if ti == nil {
		return false
	}
	if ti.Password {
		ti.history.clear()
		return false
	}
	ti.clampSelection()
	snap, ok := ti.history.undoStep(ti.Runes, ti.Cursor, ti.SelAnchor)
	if !ok {
		return false
	}
	ti.Runes = []rune(snap.text)
	ti.Cursor = snap.cursor
	ti.SelAnchor = snap.selAnchor
	ti.clampSelection()
	ti.cachedDirty = true
	ti.blinkEpoch = time.Now()
	return true
}

func (ti *TextInput) Redo() bool {
	if ti == nil {
		return false
	}
	if ti.Password {
		ti.history.clear()
		return false
	}
	ti.clampSelection()
	snap, ok := ti.history.redoStep(ti.Runes, ti.Cursor, ti.SelAnchor)
	if !ok {
		return false
	}
	ti.Runes = []rune(snap.text)
	ti.Cursor = snap.cursor
	ti.SelAnchor = snap.selAnchor
	ti.clampSelection()
	ti.cachedDirty = true
	ti.blinkEpoch = time.Now()
	return true
}

func (ti *TextInput) recordEdit(kind textEditKind, now time.Time) {
	if ti.Password {
		return
	}
	ti.history.recordBeforeEdit(kind, ti.Runes, ti.Cursor, ti.SelAnchor, now)
}

func (ti *TextInput) commitEdit(kind textEditKind, now time.Time) {
	if ti.Password {
		return
	}
	ti.history.commitAfterEdit(kind, ti.Runes, ti.Cursor, now)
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
	ti.clampSelection()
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
	if idx > len(ti.Runes) {
		idx = len(ti.Runes)
	}
	disp := ti.displayString()
	var byteEnd int
	if ti.Password && !ti.ShowPassword {
		byteEnd = min(idx*len("•"), len(disp))
	} else {
		for rCount := 0; rCount < idx && byteEnd < len(disp); rCount++ {
			_, sz := utf8.DecodeRuneInString(disp[byteEnd:])
			byteEnd += sz
		}
	}
	w, _ := render.MeasureText(disp[:byteEnd], ti.FontID, ti.FontSize, scale)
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

func sanitizeSingleLineRunes(s string) []rune {
	var added []rune
	for _, rn := range s {
		if rn == '\n' || rn == '\r' || rn == '\t' {
			added = append(added, ' ')
		} else if rn >= 0x20 && rn != 0x7F && utf8.ValidRune(rn) {
			added = append(added, rn)
		}
	}
	return added
}

func (ti *TextInput) insertRunes(added []rune) {
	ti.deleteSelection()
	tail := slices.Clone(ti.Runes[ti.Cursor:])
	ti.Runes = append(ti.Runes[:ti.Cursor], added...)
	ti.Runes = append(ti.Runes, tail...)
	ti.Cursor += len(added)
	ti.SelAnchor = ti.Cursor
}

func (ti *TextInput) insertSanitized(s string) bool {
	added := sanitizeSingleLineRunes(s)
	if len(added) == 0 {
		return false
	}
	ti.insertRunes(added)
	return true
}

// CaretRect returns the logical caret rectangle for OS IME positioning.
func (ti *TextInput) CaretRect(r core.Rect, scale float32) core.Rect {
	ti.clampSelection()
	padL := float32(12)
	cx := r.X + padL - ti.ScrollX + ti.runeX(ti.Cursor, scale)
	return core.Rect{X: cx, Y: r.Y + 4, W: 2, H: max(r.H-8, 12)}
}

func (ti *TextInput) Update(r core.Rect, in *core.InputSnapshot) (changed bool, redraw bool) {
	if ti == nil || in == nil {
		return false, false
	}
	ti.clampSelection()
	if ti.Password {
		ti.history.clear()
	}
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
			ti.history.breakCoalesce()
			ti.blinkEpoch = now
			redraw = true
		} else if ti.Focused {
			ti.Focused = false
			ti.SelAnchor = ti.Cursor
			ti.dragging = false
			ti.history.breakCoalesce()
			redraw = true
		}
	}

	if ti.dragging {
		if in.MouseDown {
			localX := float32(in.MouseX) - (r.X + padL) + ti.ScrollX
			idx := ti.hitRuneIndex(localX, scale)
			if idx != ti.Cursor {
				ti.Cursor = idx
				ti.history.breakCoalesce()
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
		ti.history.breakCoalesce()
		return false, redraw
	}
	if ti.preeditText != in.PreeditUTF8 {
		ti.preeditText = in.PreeditUTF8
		redraw = true
	}

	shift := (in.Mods & core.ModShift) != 0
	alt := (in.Mods & core.ModAlt) != 0
	ctrl := (in.Mods & core.ModCtrl) != 0
	super := (in.Mods & core.ModSuper) != 0
	shortcut := (ctrl || super) && !alt
	now := time.Now()

	switch in.KeyPressed {
	case core.KeyEsc:
		ti.Focused = false
		ti.SelAnchor = ti.Cursor
		ti.history.breakCoalesce()
		return false, true
	case core.KeyBackspace:
		if ti.hasSelection() {
			ti.recordEdit(textEditDiscrete, now)
			ti.deleteSelection()
			ti.commitEdit(textEditDiscrete, now)
			changed, redraw = true, true
		} else if ti.Cursor > 0 {
			if ctrl {
				ti.recordEdit(textEditDiscrete, now)
				prev := prevWordIndex(ti.Runes, ti.Cursor)
				ti.Runes = append(ti.Runes[:prev], ti.Runes[ti.Cursor:]...)
				ti.Cursor = prev
				ti.SelAnchor = prev
				ti.commitEdit(textEditDiscrete, now)
			} else {
				kind := textEditDeleteBackSpace
				if isWordRune(ti.Runes[ti.Cursor-1]) {
					kind = textEditDeleteBackWord
				}
				ti.recordEdit(kind, now)
				ti.Runes = append(ti.Runes[:ti.Cursor-1], ti.Runes[ti.Cursor:]...)
				ti.Cursor--
				ti.SelAnchor = ti.Cursor
				ti.commitEdit(kind, now)
			}
			changed, redraw = true, true
		}
	case core.KeyDelete:
		if ti.hasSelection() {
			ti.recordEdit(textEditDiscrete, now)
			ti.deleteSelection()
			ti.commitEdit(textEditDiscrete, now)
			changed, redraw = true, true
		} else if ti.Cursor < len(ti.Runes) {
			if ctrl {
				ti.recordEdit(textEditDiscrete, now)
				nxt := nextWordIndex(ti.Runes, ti.Cursor)
				ti.Runes = append(ti.Runes[:ti.Cursor], ti.Runes[nxt:]...)
				ti.commitEdit(textEditDiscrete, now)
			} else {
				kind := textEditDeleteFwdSpace
				if isWordRune(ti.Runes[ti.Cursor]) {
					kind = textEditDeleteFwdWord
				}
				ti.recordEdit(kind, now)
				ti.Runes = append(ti.Runes[:ti.Cursor], ti.Runes[ti.Cursor+1:]...)
				ti.commitEdit(kind, now)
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
		ti.history.breakCoalesce()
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
		ti.history.breakCoalesce()
		redraw = true
	case core.KeyHome:
		ti.Cursor = 0
		if !shift {
			ti.SelAnchor = 0
		}
		ti.history.breakCoalesce()
		redraw = true
	case core.KeyEnd:
		ti.Cursor = len(ti.Runes)
		if !shift {
			ti.SelAnchor = ti.Cursor
		}
		ti.history.breakCoalesce()
		redraw = true
	case 'A', 'a':
		if shortcut {
			ti.SelAnchor = 0
			ti.Cursor = len(ti.Runes)
			ti.history.breakCoalesce()
			redraw = true
		}
	case 'C', 'c':
		if shortcut && !ti.Password && in.ClipboardSet != nil {
			if ti.hasSelection() {
				a, b := ti.selRange()
				in.ClipboardSet(string(ti.Runes[a:b]))
			} else if len(ti.Runes) > 0 {
				in.ClipboardSet(string(ti.Runes))
			}
		}
	case 'X', 'x':
		if shortcut && !ti.Password && in.ClipboardSet != nil {
			if ti.hasSelection() {
				a, b := ti.selRange()
				in.ClipboardSet(string(ti.Runes[a:b]))
				ti.recordEdit(textEditDiscrete, now)
				ti.deleteSelection()
				ti.commitEdit(textEditDiscrete, now)
				changed, redraw = true, true
			} else if len(ti.Runes) > 0 {
				in.ClipboardSet(string(ti.Runes))
				ti.recordEdit(textEditDiscrete, now)
				ti.Runes = ti.Runes[:0]
				ti.Cursor = 0
				ti.SelAnchor = 0
				ti.commitEdit(textEditDiscrete, now)
				changed, redraw = true, true
			}
		}
	case 'V', 'v':
		if shortcut && in.ClipboardGet != nil {
			clip := strings.TrimRight(in.ClipboardGet(), "\r\n")
			added := sanitizeSingleLineRunes(clip)
			if len(added) > 0 {
				ti.recordEdit(textEditDiscrete, now)
				ti.insertRunes(added)
				ti.commitEdit(textEditDiscrete, now)
				changed, redraw = true, true
			}
		}
	case 'Z', 'z':
		if shortcut {
			if shift {
				if ti.Redo() {
					changed, redraw = true, true
				}
			} else if ti.Undo() {
				changed, redraw = true, true
			}
		}
	case 'Y', 'y':
		if shortcut && !shift {
			if ti.Redo() {
				changed, redraw = true, true
			}
		}
	}

	if len(in.TextUTF8) > 0 && !shortcut && in.KeyPressed != core.KeyTab {
		added := sanitizeSingleLineRunes(in.TextUTF8)
		if len(added) > 0 {
			kind := classifyInsertedRunes(added, ti.hasSelection())
			ti.recordEdit(kind, now)
			ti.insertRunes(added)
			ti.commitEdit(kind, now)
			changed, redraw = true, true
		}
	}

	if redraw {
		ti.blinkEpoch = now
		ti.EnsureCursorVisible(r, scale)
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
	if ti == nil {
		return
	}
	ti.clampSelection()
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
	th := render.LineHeight(ti.FontID, ti.FontSize, u.Scale)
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
