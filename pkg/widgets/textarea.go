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

// Multiline TextArea Widget (Word-Wrap, Newlines, Up/Down, Word Select, Clipboard)

type wrappedLine struct {
	start int // inclusive rune index in ta.Runes
	end   int // exclusive rune index (excluding trailing '\n')
}

type TextArea struct {
	Runes         []rune
	Placeholder   string
	Focused       bool
	Cursor        int
	SelAnchor     int
	ScrollY       float32
	FontSize      int
	FontID        core.FontID
	LineHeight    float32
	dragging      bool
	blinkEpoch    time.Time
	lastClickTime time.Time
	lastClickX    int
	lastClickY    int
	focusID       string
	history       textUndoHistory
}

func NewTextArea(placeholder string, fontSize int) *TextArea {
	return &TextArea{
		Placeholder: placeholder,
		FontSize:    fontSize,
		FontID:      core.FontSans,
		LineHeight:  float32(fontSize) * 1.55,
		blinkEpoch:  time.Now(),
	}
}

func (ta *TextArea) Value() string {
	return string(ta.Runes)
}

func (ta *TextArea) SetValue(s string) {
	ta.Runes = []rune(strings.ReplaceAll(s, "\r\n", "\n"))
	ta.Cursor = len(ta.Runes)
	ta.SelAnchor = ta.Cursor
	ta.ScrollY = 0
	ta.history.clear()
}

func (ta *TextArea) ensureDefaults() {
	if ta.FontSize <= 0 {
		ta.FontSize = 13
	}
	if ta.LineHeight <= 0 {
		ta.LineHeight = 20
	}
}

func (ta *TextArea) clampSelection() {
	ta.ensureDefaults()
	n := len(ta.Runes)
	ta.Cursor = clampTextPos(ta.Cursor, n)
	ta.SelAnchor = clampTextPos(ta.SelAnchor, n)
}

func (ta *TextArea) ClearHistory() {
	if ta == nil {
		return
	}
	ta.history.clear()
}

func (ta *TextArea) CanUndo() bool {
	if ta == nil {
		return false
	}
	return ta.history.canUndo()
}

func (ta *TextArea) CanRedo() bool {
	if ta == nil {
		return false
	}
	return ta.history.canRedo()
}

func (ta *TextArea) Undo() bool {
	if ta == nil {
		return false
	}
	ta.clampSelection()
	snap, ok := ta.history.undoStep(ta.Runes, ta.Cursor, ta.SelAnchor)
	if !ok {
		return false
	}
	ta.Runes = []rune(snap.text)
	ta.Cursor = snap.cursor
	ta.SelAnchor = snap.selAnchor
	ta.clampSelection()
	ta.blinkEpoch = time.Now()
	return true
}

func (ta *TextArea) Redo() bool {
	if ta == nil {
		return false
	}
	ta.clampSelection()
	snap, ok := ta.history.redoStep(ta.Runes, ta.Cursor, ta.SelAnchor)
	if !ok {
		return false
	}
	ta.Runes = []rune(snap.text)
	ta.Cursor = snap.cursor
	ta.SelAnchor = snap.selAnchor
	ta.clampSelection()
	ta.blinkEpoch = time.Now()
	return true
}

func (ta *TextArea) hasSelection() bool {
	return ta.SelAnchor != ta.Cursor
}

func (ta *TextArea) selRange() (int, int) {
	if ta.Cursor < ta.SelAnchor {
		return ta.Cursor, ta.SelAnchor
	}
	return ta.SelAnchor, ta.Cursor
}

func (ta *TextArea) deleteSelection() bool {
	ta.clampSelection()
	if !ta.hasSelection() {
		return false
	}
	a, b := ta.selRange()
	ta.Runes = append(ta.Runes[:a], ta.Runes[b:]...)
	ta.Cursor = a
	ta.SelAnchor = a
	return true
}

func (ta *TextArea) wrapLines(maxW float32, scale float32) []wrappedLine {
	if maxW < 40 {
		maxW = 40
	}
	n := len(ta.Runes)
	if n == 0 {
		return []wrappedLine{{0, 0}}
	}
	var lines []wrappedLine
	i := 0
	for i <= n {
		// Find next hard newline
		nl := i
		for nl < n && ta.Runes[nl] != '\n' {
			nl++
		}
		if nl == i {
			lines = append(lines, wrappedLine{i, i})
		} else {
			segStart := i
			for segStart < nl {
				// Binary search longest prefix that fits maxW
				lo, hi := segStart+1, nl
				best := segStart + 1
				for lo <= hi {
					mid := (lo + hi) / 2
					w, _ := render.MeasureText(string(ta.Runes[segStart:mid]), ta.FontID, ta.FontSize, scale)
					if w <= maxW {
						best = mid
						lo = mid + 1
					} else {
						hi = mid - 1
					}
				}
				end := best
				if end < nl {
					// Soft-wrap at last space if available
					sp := -1
					for k := end; k > segStart; k-- {
						if ta.Runes[k-1] == ' ' {
							sp = k
							break
						}
					}
					if sp > segStart {
						end = sp
					}
				}
				lines = append(lines, wrappedLine{segStart, end})
				segStart = end
			}
		}
		if nl == n {
			break
		}
		i = nl + 1
	}
	return lines
}

func (ta *TextArea) locateCursor(lines []wrappedLine, scale float32) (lineIdx int, x float32) {
	for i, ln := range lines {
		if ta.Cursor >= ln.start && ta.Cursor <= ln.end {
			// If at wrap boundary where next line starts at same index, prefer next line if cursor == next.start
			if i+1 < len(lines) && ta.Cursor == lines[i+1].start && ta.Cursor == ln.end && ln.end < len(ta.Runes) && ta.Runes[ln.end] != '\n' {
				continue
			}
			w, _ := render.MeasureText(string(ta.Runes[ln.start:ta.Cursor]), ta.FontID, ta.FontSize, scale)
			return i, w
		}
	}
	last := len(lines) - 1
	w, _ := render.MeasureText(string(ta.Runes[lines[last].start:lines[last].end]), ta.FontID, ta.FontSize, scale)
	return last, w
}

func (ta *TextArea) hitRuneOnLine(ln wrappedLine, localX float32, scale float32) int {
	if localX <= 0 || ln.end <= ln.start {
		return ln.start
	}
	bestIdx := ln.start
	bestDist := float32(math.Abs(float64(localX)))
	for i := ln.start + 1; i <= ln.end; i++ {
		w, _ := render.MeasureText(string(ta.Runes[ln.start:i]), ta.FontID, ta.FontSize, scale)
		d := float32(math.Abs(float64(localX - w)))
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	return bestIdx
}

func sanitizeMultilineRunes(s string) []rune {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	var added []rune
	for _, rn := range s {
		if rn == '\n' {
			added = append(added, '\n')
		} else if rn == '\t' {
			added = append(added, ' ', ' ')
		} else if rn >= 0x20 && rn != 0x7F && utf8.ValidRune(rn) {
			added = append(added, rn)
		}
	}
	return added
}

func (ta *TextArea) insertRunes(added []rune) {
	ta.deleteSelection()
	tail := slices.Clone(ta.Runes[ta.Cursor:])
	ta.Runes = append(ta.Runes[:ta.Cursor], added...)
	ta.Runes = append(ta.Runes, tail...)
	ta.Cursor += len(added)
	ta.SelAnchor = ta.Cursor
}

func (ta *TextArea) InsertMultiline(s string) bool {
	ta.clampSelection()
	added := sanitizeMultilineRunes(s)
	if len(added) == 0 {
		return false
	}
	ta.insertRunes(added)
	return true
}

func (ta *TextArea) Stats() (linesCount, wordsCount, charsCount int) {
	charsCount = len(ta.Runes)
	linesCount = 1
	inWord := false
	for _, r := range ta.Runes {
		if r == '\n' {
			linesCount++
		}
		if isWordRune(r) {
			if !inWord {
				wordsCount++
				inWord = true
			}
		} else {
			inWord = false
		}
	}
	return
}

// FocusID returns a stable per-widget focus identifier.
func (ta *TextArea) FocusID() string {
	if ta == nil {
		return ""
	}
	if ta.focusID == "" {
		ta.focusID = allocTextFocusID("ta#")
	}
	return ta.focusID
}

// Focus activates text editing on ta, placing the caret at the end of existing text
// and resetting the cursor blink timer.
func (ta *TextArea) Focus() {
	if ta == nil {
		return
	}
	ta.Focused = true
	ta.Cursor = len(ta.Runes)
	ta.SelAnchor = ta.Cursor
	ta.dragging = false
	ta.blinkEpoch = time.Now()
	ta.history.breakCoalesce()
}

// EnsureCursorVisible adjusts vertical scroll so the caret stays inside r.
func (ta *TextArea) EnsureCursorVisible(r core.Rect, scale float32) {
	if ta == nil {
		return
	}
	if scale <= 0.1 {
		scale = 1.0
	}
	ta.clampSelection()
	padX, padY := float32(14), float32(12)
	innerW := r.W - padX*2 - 12
	lines := ta.wrapLines(innerW, scale)
	li, _ := ta.locateCursor(lines, scale)
	cy := float32(li) * ta.LineHeight
	viewH := r.H - padY*2
	if cy-ta.ScrollY < 0 {
		ta.ScrollY = cy
	}
	if cy+ta.LineHeight-ta.ScrollY > viewH {
		ta.ScrollY = cy + ta.LineHeight - viewH
	}
	if ta.ScrollY < 0 {
		ta.ScrollY = 0
	}
}

// CaretRect returns the logical caret rectangle for OS IME positioning.
func (ta *TextArea) CaretRect(r core.Rect, scale float32) core.Rect {
	if ta == nil {
		return core.Rect{}
	}
	if scale <= 0.1 {
		scale = 1.0
	}
	ta.clampSelection()
	padX, padY := float32(14), float32(12)
	innerW := r.W - padX*2 - 12
	lines := ta.wrapLines(innerW, scale)
	li, cx := ta.locateCursor(lines, scale)
	ly := r.Y + padY + float32(li)*ta.LineHeight - ta.ScrollY
	return core.Rect{X: r.X + padX + cx, Y: ly, W: 2, H: max(ta.LineHeight-3, 12)}
}

func (ta *TextArea) Update(r core.Rect, in *core.InputSnapshot) (changed bool, redraw bool) {
	if ta == nil || in == nil {
		return false, false
	}
	ta.clampSelection()
	scale := in.EffectiveScale()
	inside := r.Contains(float32(in.MouseX), float32(in.MouseY))
	padX, padY := float32(14), float32(12)
	innerW := r.W - padX*2 - 12
	lines := ta.wrapLines(innerW, scale)

	maxScroll := float32(len(lines))*ta.LineHeight - (r.H - padY*2)
	if maxScroll < 0 {
		maxScroll = 0
	}

	if inside && in.ScrollY != 0 {
		ta.ScrollY += float32(in.ScrollY) * 0.7
		if ta.ScrollY < 0 {
			ta.ScrollY = 0
		}
		if ta.ScrollY > maxScroll {
			ta.ScrollY = maxScroll
		}
		redraw = true
	}

	hitPoint := func(mx, my int) int {
		ly := float32(my) - (r.Y + padY) + ta.ScrollY
		li := max(int(ly/ta.LineHeight), 0)
		if li >= len(lines) {
			li = len(lines) - 1
		}
		lx := float32(mx) - (r.X + padX)
		return ta.hitRuneOnLine(lines[li], lx, scale)
	}

	pressed := in.JustPressed() || (in.Clicked && !in.PrevDown)
	if pressed {
		if inside {
			if !ta.Focused {
				ta.Focused = true
				redraw = true
			}
			idx := hitPoint(in.MouseX, in.MouseY)
			now := time.Now()
			isDouble := now.Sub(ta.lastClickTime) < 350*time.Millisecond &&
				math.Abs(float64(in.MouseX-ta.lastClickX)) <= 6 &&
				math.Abs(float64(in.MouseY-ta.lastClickY)) <= 6
			ta.lastClickTime = now
			ta.lastClickX = in.MouseX
			ta.lastClickY = in.MouseY

			if isDouble && len(ta.Runes) > 0 {
				a, b := wordRangeAt(ta.Runes, idx)
				ta.SelAnchor = a
				ta.Cursor = b
				ta.dragging = false
			} else {
				ta.Cursor = idx
				if (in.Mods & core.ModShift) == 0 {
					ta.SelAnchor = idx
				}
				ta.dragging = in.MouseDown
			}
			ta.history.breakCoalesce()
			ta.blinkEpoch = now
			redraw = true
		} else if ta.Focused {
			ta.Focused = false
			ta.SelAnchor = ta.Cursor
			ta.dragging = false
			ta.history.breakCoalesce()
			redraw = true
		}
	}

	if ta.dragging {
		if in.MouseDown {
			idx := hitPoint(in.MouseX, in.MouseY)
			if idx != ta.Cursor {
				ta.Cursor = idx
				ta.history.breakCoalesce()
				ta.blinkEpoch = time.Now()
				redraw = true
			}
		} else {
			ta.dragging = false
		}
	}

	if !ta.Focused {
		if ta.SelAnchor != ta.Cursor {
			ta.SelAnchor = ta.Cursor
			redraw = true
		}
		ta.dragging = false
		ta.history.breakCoalesce()
		return false, redraw
	}

	shift := (in.Mods & core.ModShift) != 0
	alt := (in.Mods & core.ModAlt) != 0
	ctrl := (in.Mods & core.ModCtrl) != 0
	super := (in.Mods & core.ModSuper) != 0
	shortcut := (ctrl || super) && !alt
	now := time.Now()

	switch in.KeyPressed {
	case core.KeyEsc:
		ta.Focused = false
		ta.SelAnchor = ta.Cursor
		ta.history.breakCoalesce()
		return false, true
	case core.KeyEnter:
		ta.history.recordBeforeEdit(textEditDiscrete, ta.Runes, ta.Cursor, ta.SelAnchor, now)
		ta.insertRunes([]rune{'\n'})
		ta.history.commitAfterEdit(textEditDiscrete, ta.Runes, ta.Cursor, now)
		changed, redraw = true, true
	case core.KeyBackspace:
		if ta.hasSelection() {
			ta.history.recordBeforeEdit(textEditDiscrete, ta.Runes, ta.Cursor, ta.SelAnchor, now)
			ta.deleteSelection()
			ta.history.commitAfterEdit(textEditDiscrete, ta.Runes, ta.Cursor, now)
			changed, redraw = true, true
		} else if ta.Cursor > 0 {
			if ctrl {
				ta.history.recordBeforeEdit(textEditDiscrete, ta.Runes, ta.Cursor, ta.SelAnchor, now)
				prev := prevWordIndex(ta.Runes, ta.Cursor)
				ta.Runes = append(ta.Runes[:prev], ta.Runes[ta.Cursor:]...)
				ta.Cursor = prev
				ta.SelAnchor = prev
				ta.history.commitAfterEdit(textEditDiscrete, ta.Runes, ta.Cursor, now)
			} else {
				kind := textEditDeleteBackSpace
				if isWordRune(ta.Runes[ta.Cursor-1]) {
					kind = textEditDeleteBackWord
				}
				ta.history.recordBeforeEdit(kind, ta.Runes, ta.Cursor, ta.SelAnchor, now)
				ta.Runes = append(ta.Runes[:ta.Cursor-1], ta.Runes[ta.Cursor:]...)
				ta.Cursor--
				ta.SelAnchor = ta.Cursor
				ta.history.commitAfterEdit(kind, ta.Runes, ta.Cursor, now)
			}
			changed, redraw = true, true
		}
	case core.KeyDelete:
		if ta.hasSelection() {
			ta.history.recordBeforeEdit(textEditDiscrete, ta.Runes, ta.Cursor, ta.SelAnchor, now)
			ta.deleteSelection()
			ta.history.commitAfterEdit(textEditDiscrete, ta.Runes, ta.Cursor, now)
			changed, redraw = true, true
		} else if ta.Cursor < len(ta.Runes) {
			if ctrl {
				ta.history.recordBeforeEdit(textEditDiscrete, ta.Runes, ta.Cursor, ta.SelAnchor, now)
				nxt := nextWordIndex(ta.Runes, ta.Cursor)
				ta.Runes = append(ta.Runes[:ta.Cursor], ta.Runes[nxt:]...)
				ta.history.commitAfterEdit(textEditDiscrete, ta.Runes, ta.Cursor, now)
			} else {
				kind := textEditDeleteFwdSpace
				if isWordRune(ta.Runes[ta.Cursor]) {
					kind = textEditDeleteFwdWord
				}
				ta.history.recordBeforeEdit(kind, ta.Runes, ta.Cursor, ta.SelAnchor, now)
				ta.Runes = append(ta.Runes[:ta.Cursor], ta.Runes[ta.Cursor+1:]...)
				ta.history.commitAfterEdit(kind, ta.Runes, ta.Cursor, now)
			}
			changed, redraw = true, true
		}
	case core.KeyLeft:
		if ctrl {
			ta.Cursor = prevWordIndex(ta.Runes, ta.Cursor)
		} else if ta.Cursor > 0 {
			ta.Cursor--
		}
		if !shift {
			ta.SelAnchor = ta.Cursor
		}
		ta.history.breakCoalesce()
		redraw = true
	case core.KeyRight:
		if ctrl {
			ta.Cursor = nextWordIndex(ta.Runes, ta.Cursor)
		} else if ta.Cursor < len(ta.Runes) {
			ta.Cursor++
		}
		if !shift {
			ta.SelAnchor = ta.Cursor
		}
		ta.history.breakCoalesce()
		redraw = true
	case core.KeyUp:
		li, cx := ta.locateCursor(lines, scale)
		if li > 0 {
			ta.Cursor = ta.hitRuneOnLine(lines[li-1], cx, scale)
		} else {
			ta.Cursor = 0
		}
		if !shift {
			ta.SelAnchor = ta.Cursor
		}
		ta.history.breakCoalesce()
		redraw = true
	case core.KeyDown:
		li, cx := ta.locateCursor(lines, scale)
		if li+1 < len(lines) {
			ta.Cursor = ta.hitRuneOnLine(lines[li+1], cx, scale)
		} else {
			ta.Cursor = len(ta.Runes)
		}
		if !shift {
			ta.SelAnchor = ta.Cursor
		}
		ta.history.breakCoalesce()
		redraw = true
	case core.KeyHome:
		li, _ := ta.locateCursor(lines, scale)
		ta.Cursor = lines[li].start
		if !shift {
			ta.SelAnchor = ta.Cursor
		}
		ta.history.breakCoalesce()
		redraw = true
	case core.KeyEnd:
		li, _ := ta.locateCursor(lines, scale)
		ta.Cursor = lines[li].end
		if !shift {
			ta.SelAnchor = ta.Cursor
		}
		ta.history.breakCoalesce()
		redraw = true
	case 'A', 'a':
		if shortcut {
			ta.SelAnchor = 0
			ta.Cursor = len(ta.Runes)
			ta.history.breakCoalesce()
			redraw = true
		}
	case 'C', 'c':
		if shortcut && in.ClipboardSet != nil {
			if ta.hasSelection() {
				a, b := ta.selRange()
				in.ClipboardSet(string(ta.Runes[a:b]))
			} else if len(ta.Runes) > 0 {
				in.ClipboardSet(string(ta.Runes))
			}
		}
	case 'X', 'x':
		if shortcut && in.ClipboardSet != nil {
			if ta.hasSelection() {
				a, b := ta.selRange()
				in.ClipboardSet(string(ta.Runes[a:b]))
				ta.history.recordBeforeEdit(textEditDiscrete, ta.Runes, ta.Cursor, ta.SelAnchor, now)
				ta.deleteSelection()
				ta.history.commitAfterEdit(textEditDiscrete, ta.Runes, ta.Cursor, now)
				changed, redraw = true, true
			} else if len(ta.Runes) > 0 {
				in.ClipboardSet(string(ta.Runes))
				ta.history.recordBeforeEdit(textEditDiscrete, ta.Runes, ta.Cursor, ta.SelAnchor, now)
				ta.Runes = ta.Runes[:0]
				ta.Cursor = 0
				ta.SelAnchor = 0
				ta.history.commitAfterEdit(textEditDiscrete, ta.Runes, ta.Cursor, now)
				changed, redraw = true, true
			}
		}
	case 'V', 'v':
		if shortcut && in.ClipboardGet != nil {
			added := sanitizeMultilineRunes(in.ClipboardGet())
			if len(added) > 0 {
				ta.history.recordBeforeEdit(textEditDiscrete, ta.Runes, ta.Cursor, ta.SelAnchor, now)
				ta.insertRunes(added)
				ta.history.commitAfterEdit(textEditDiscrete, ta.Runes, ta.Cursor, now)
				changed, redraw = true, true
			}
		}
	case 'Z', 'z':
		if shortcut {
			if shift {
				if ta.Redo() {
					changed, redraw = true, true
				}
			} else if ta.Undo() {
				changed, redraw = true, true
			}
		}
	case 'Y', 'y':
		if shortcut && !shift {
			if ta.Redo() {
				changed, redraw = true, true
			}
		}
	}

	if len(in.TextUTF8) > 0 && !shortcut && in.KeyPressed != core.KeyTab {
		added := sanitizeMultilineRunes(in.TextUTF8)
		if len(added) > 0 {
			kind := classifyInsertedRunes(added, ta.hasSelection())
			ta.history.recordBeforeEdit(kind, ta.Runes, ta.Cursor, ta.SelAnchor, now)
			ta.insertRunes(added)
			ta.history.commitAfterEdit(kind, ta.Runes, ta.Cursor, now)
			changed, redraw = true, true
		}
	}

	if redraw {
		ta.blinkEpoch = now
		ta.EnsureCursorVisible(r, scale)
	}
	return changed, redraw
}

// NextBlinkMs returns milliseconds until the next caret blink toggle, or 0 if unfocused.
func (ta *TextArea) NextBlinkMs() int {
	if ta == nil || !ta.Focused {
		return 0
	}
	if ta.blinkEpoch.IsZero() {
		ta.blinkEpoch = time.Now()
	}
	rem := 530 - int(time.Since(ta.blinkEpoch).Milliseconds()%530)
	if rem < 16 {
		return 16
	}
	return rem
}

func (ta *TextArea) Draw(u *render.UIBuilder, pal *core.ThemePalette, r core.Rect, accent uint32) {
	if ta == nil {
		return
	}
	ta.clampSelection()
	pal = core.ResolveTheme(pal)
	if accent == 0 {
		accent = pal.Accent
	}
	bg := pal.Sunken
	bdr := pal.InputBorder
	bw := float32(1.0)
	if ta.Focused {
		bdr = accent
		bw = 1.5
	}
	u.Rect(r.X, r.Y, r.W, r.H, bg, 0, bdr, 6, bw)

	padX, padY := float32(14), float32(12)
	innerW := r.W - padX*2 - 12
	lines := ta.wrapLines(innerW, u.Scale)

	u.PushClip(r.X+4, r.Y+4, r.W-14, r.H-8)

	if len(ta.Runes) == 0 {
		u.Text(r.X+padX, r.Y+padY, ta.FontID, ta.FontSize, pal.InputPlace, ta.Placeholder)
	} else {
		selA, selB := ta.selRange()
		hasSel := ta.Focused && ta.hasSelection()
		for i, ln := range lines {
			ly := r.Y + padY + float32(i)*ta.LineHeight - ta.ScrollY
			if ly+ta.LineHeight < r.Y || ly > r.Y+r.H {
				continue
			}
			if hasSel && selB > ln.start && selA < ln.end {
				a := max(selA, ln.start)
				b := min(selB, ln.end)
				sx0, _ := render.MeasureText(string(ta.Runes[ln.start:a]), ta.FontID, ta.FontSize, u.Scale)
				sx1, _ := render.MeasureText(string(ta.Runes[ln.start:b]), ta.FontID, ta.FontSize, u.Scale)
				if sx1-sx0 < 4 {
					sx1 = sx0 + 4
				}
				u.Rect(r.X+padX+sx0, ly-1, sx1-sx0, ta.LineHeight-2, core.WithAlpha(accent, 96), 0, 0, 3, 0)
			}
			if ln.end > ln.start {
				u.Text(r.X+padX, ly+2, ta.FontID, ta.FontSize, pal.TextPrimary, string(ta.Runes[ln.start:ln.end]))
			}
		}
	}

	if ta.Focused {
		blinkPhase := int(time.Since(ta.blinkEpoch).Milliseconds()/530) % 2
		if blinkPhase == 0 {
			li, cx := ta.locateCursor(lines, u.Scale)
			ly := r.Y + padY + float32(li)*ta.LineHeight - ta.ScrollY
			u.Rect(r.X+padX+cx, ly, 2, ta.LineHeight-3, accent, 0, 0, 1, 0)
		}
	}

	u.PopClip()

	// Subtle scrollbar if content overflows
	totalH := float32(len(lines))*ta.LineHeight + padY*2
	if totalH > r.H {
		trackX := r.X + r.W - 10
		trackY := r.Y + 8
		trackH := r.H - 16
		if trackH > 0 {
			thumbH := trackH * (r.H / totalH)
			if thumbH < 24 {
				thumbH = 24
			}
			if thumbH > trackH {
				thumbH = trackH
			}
			maxS := totalH - r.H
			ratio := ta.ScrollY / maxS
			if ratio < 0 {
				ratio = 0
			}
			if ratio > 1 {
				ratio = 1
			}
			thumbY := trackY + ratio*(trackH-thumbH)
			u.Rect(trackX, thumbY, 5, thumbH, pal.TextMuted, 0, 0, 2.5, 0)
		}
	}
}
