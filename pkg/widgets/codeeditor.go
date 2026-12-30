package widgets

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

type tokenKind uint8

const (
	tokPlain tokenKind = iota
	tokKeyword
	tokType
	tokString
	tokComment
	tokNumber
)

type codeToken struct {
	Kind tokenKind
	Text string
}

type codeLine struct {
	Runes       []rune
	Str         string
	Tokens      []codeToken
	TokWidths   []float32
	HasTab      bool
	WidthScale  float32
	WidthFontSz int
}

type codeSnapshot struct {
	Text       string
	CursorLine int
	CursorCol  int
}

// EditorDiagSeverity represents the visual severity of an inline editor diagnostic.
type EditorDiagSeverity uint8

const (
	DiagError   EditorDiagSeverity = 1
	DiagWarning EditorDiagSeverity = 2
	DiagInfo    EditorDiagSeverity = 3
	DiagHint    EditorDiagSeverity = 4
)

// EditorDiagnostic describes a single underlined diagnostic range inside CodeEditor.
type EditorDiagnostic struct {
	Line     int
	StartCol int
	EndCol   int
	Severity EditorDiagSeverity
	Message  string
}

// EditorCompletion describes one entry in the CodeEditor completion popup.
type EditorCompletion struct {
	Label      string
	Detail     string
	InsertText string
}

// CodeEditor is a lightweight, syntax-highlighted monospace code editor
// with line numbers, mouse & Shift-arrow selection, Ctrl+C/V/X clipboard,
// undo/redo history, and optional LSP overlays.
type CodeEditor struct {
	Lang       string
	lines      []codeLine
	CursorLine int
	CursorCol  int
	Focused    bool
	FontSize   int
	LineH      float32
	TabSize    int
	Scroll     *ScrollView

	// Selection anchor (when HasSel is true, selection spans Anchor -> Cursor)
	HasSel     bool
	AnchorLine int
	AnchorCol  int
	dragging   bool

	// LSP diagnostics, hover tooltip, and completion popup state
	Diagnostics         []EditorDiagnostic
	HoverText           string
	HoverLine           int
	HoverCol            int
	Completions         []EditorCompletion
	CompletionOpen      bool
	CompletionIdx       int
	OnChange            func(text string)
	OnCompletionRequest func(line, col int)
	OnHoverRequest      func(line, col int)
	hoverDiagActive     bool
	hoverDiagIdx        int
	preeditText         string
	lastCaretRect       core.Rect

	// Undo / Redo history (capped at 64 snapshots)
	undoStack []codeSnapshot
	redoStack []codeSnapshot

	blinkEpoch   time.Time
	sb           core.StrBuf
	cachedCharW  float32
	cachedScale  float32
	cachedFontSz int
	cachedNumW   [128]float32
	cachedNumSc  float32
}

// NewCodeEditor creates a syntax-highlighted CodeEditor for "go", "c", "js", or "sql".
func NewCodeEditor(lang, source string) *CodeEditor {
	ce := &CodeEditor{
		Lang:         strings.ToLower(lang),
		FontSize:     13,
		LineH:        20,
		TabSize:      4,
		Scroll:       NewScrollView(),
		hoverDiagIdx: -1,
		blinkEpoch:   time.Now(),
	}
	ce.SetText(source)
	return ce
}

// SetDiagnostics replaces the editor's diagnostic list (called off the Draw path).
func (ce *CodeEditor) ensureScroll() *ScrollView {
	if ce.Scroll == nil {
		ce.Scroll = NewScrollView()
	}
	if ce.LineH <= 0 {
		ce.LineH = 20
	}
	if ce.FontSize <= 0 {
		ce.FontSize = 13
	}
	if ce.TabSize <= 0 {
		ce.TabSize = 4
	}
	if len(ce.lines) == 0 {
		ce.lines = append(ce.lines, codeLine{})
	}
	return ce.Scroll
}

func (ce *CodeEditor) charWidth(scale float32) float32 {
	if ce.cachedCharW >= 4 && ce.cachedScale == scale && ce.cachedFontSz == ce.FontSize {
		return ce.cachedCharW
	}
	w, _ := render.MeasureText("M", core.FontMono, ce.FontSize, scale)
	if w < 4 {
		w = 7.8
	}
	ce.cachedCharW = w
	ce.cachedScale = scale
	ce.cachedFontSz = ce.FontSize
	return w
}

func (ce *CodeEditor) lineNumWidth(lineNum int, s string, scale float32) float32 {
	if ce.cachedNumSc != scale {
		clear(ce.cachedNumW[:])
		ce.cachedNumSc = scale
	}
	if lineNum >= 0 && lineNum < len(ce.cachedNumW) && ce.cachedNumW[lineNum] > 0 {
		return ce.cachedNumW[lineNum]
	}
	nw, _ := render.MeasureText(s, core.FontMono, 11, scale)
	if lineNum >= 0 && lineNum < len(ce.cachedNumW) {
		ce.cachedNumW[lineNum] = nw
	}
	return nw
}

func (ce *CodeEditor) ensureLineTokWidths(ln *codeLine, scale float32) {
	if ln.WidthScale == scale && ln.WidthFontSz == ce.FontSize && len(ln.TokWidths) == len(ln.Tokens) {
		return
	}
	if cap(ln.TokWidths) < len(ln.Tokens) {
		ln.TokWidths = make([]float32, len(ln.Tokens))
	} else {
		ln.TokWidths = ln.TokWidths[:len(ln.Tokens)]
	}
	for i := range ln.Tokens {
		tw, _ := render.MeasureText(ln.Tokens[i].Text, core.FontMono, ce.FontSize, scale)
		ln.TokWidths[i] = tw
	}
	ln.HasTab = strings.IndexByte(ln.Str, '\t') >= 0
	ln.WidthScale = scale
	ln.WidthFontSz = ce.FontSize
}

// LineCount returns the number of lines in the editor buffer.
func (ce *CodeEditor) LineCount() int {
	if ce == nil {
		return 0
	}
	return len(ce.lines)
}

// LineText returns the text content of line i, or "" if out of range.
func (ce *CodeEditor) LineText(i int) string {
	if ce == nil || i < 0 || i >= len(ce.lines) {
		return ""
	}
	return ce.lines[i].Str
}

func (ce *CodeEditor) SetDiagnostics(diags []EditorDiagnostic) {
	if ce == nil {
		return
	}
	ce.Diagnostics = append(ce.Diagnostics[:0], diags...)
	ce.hoverDiagActive = false
	ce.hoverDiagIdx = -1
}

// SetHover displays a hover tooltip anchored near (line, col).
func (ce *CodeEditor) SetHover(text string, line, col int) {
	if ce == nil {
		return
	}
	ce.HoverText = text
	ce.HoverLine = line
	ce.HoverCol = col
}

// ClearHover hides any explicit hover tooltip.
func (ce *CodeEditor) ClearHover() {
	if ce == nil {
		return
	}
	ce.HoverText = ""
}

// SetCompletions populates and optionally opens the completion popup.
func (ce *CodeEditor) SetCompletions(items []EditorCompletion, open bool) {
	if ce == nil {
		return
	}
	ce.Completions = append(ce.Completions[:0], items...)
	ce.CompletionIdx = 0
	ce.CompletionOpen = open && len(ce.Completions) > 0
}

// ClearCompletions hides and clears the completion popup.
func (ce *CodeEditor) ClearCompletions() {
	if ce == nil {
		return
	}
	ce.Completions = ce.Completions[:0]
	ce.CompletionIdx = 0
	ce.CompletionOpen = false
}

// CaretRect returns the most recently drawn caret rectangle (for OS IME positioning).
func (ce *CodeEditor) CaretRect() core.Rect {
	if ce == nil {
		return core.Rect{}
	}
	return ce.lastCaretRect
}

// NextBlinkMs returns milliseconds until the next caret blink toggle, or 0 if unfocused.
func (ce *CodeEditor) NextBlinkMs() int {
	if ce == nil || !ce.Focused {
		return 0
	}
	rem := 530 - int(time.Since(ce.blinkEpoch).Milliseconds()%530)
	if rem < 16 {
		return 16
	}
	return rem
}

func (ce *CodeEditor) tabSize() int {
	if ce == nil || ce.TabSize <= 0 {
		return 4
	}
	return ce.TabSize
}

func (ce *CodeEditor) visualCol(runes []rune, col int) int {
	if col <= 0 {
		return 0
	}
	if col > len(runes) {
		col = len(runes)
	}
	tabSz := ce.tabSize()
	vcol := 0
	for i := range col {
		if runes[i] == '\t' {
			vcol += tabSz - (vcol % tabSz)
		} else {
			vcol++
		}
	}
	return vcol
}

func (ce *CodeEditor) runeColFromVisual(runes []rune, relX, charW float32) int {
	if relX <= 0 || charW <= 0 {
		return 0
	}
	tabSz := ce.tabSize()
	vcol := 0
	x := float32(0)
	for i, rn := range runes {
		step := 1
		if rn == '\t' {
			step = tabSz - (vcol % tabSz)
		}
		w := float32(step) * charW
		if relX < x+w*0.5 {
			return i
		}
		x += w
		vcol += step
	}
	return len(runes)
}

// SetText replaces the editor buffer and re-tokenizes all lines.
func (ce *CodeEditor) SetText(source string) {
	ce.loadText(source)
	ce.CursorLine = 0
	ce.CursorCol = 0
	ce.HasSel = false
	ce.undoStack = ce.undoStack[:0]
	ce.redoStack = ce.redoStack[:0]
}

func (ce *CodeEditor) loadText(source string) {
	ce.lines = ce.lines[:0]
	for ln := range strings.SplitSeq(source, "\n") {
		ln = strings.TrimSuffix(ln, "\r")
		cl := codeLine{Runes: []rune(ln), Str: ln, HasTab: strings.IndexByte(ln, '\t') >= 0}
		cl.Tokens = ceTokenizeLine(ce.Lang, ln)
		ce.lines = append(ce.lines, cl)
	}
	if len(ce.lines) == 0 {
		ce.lines = append(ce.lines, codeLine{})
	}
}

// Text returns the full editor content as a single string.
func (ce *CodeEditor) Text() string {
	var b strings.Builder
	for i := range ce.lines {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(ce.lines[i].Str)
	}
	return b.String()
}

func (ce *CodeEditor) pushUndo() {
	snap := codeSnapshot{
		Text:       ce.Text(),
		CursorLine: ce.CursorLine,
		CursorCol:  ce.CursorCol,
	}
	if len(ce.undoStack) >= 64 {
		copy(ce.undoStack, ce.undoStack[1:])
		ce.undoStack[len(ce.undoStack)-1] = snap
	} else {
		ce.undoStack = append(ce.undoStack, snap)
	}
	ce.redoStack = ce.redoStack[:0]
}

// Undo restores the previous editor state. Returns true if undone.
func (ce *CodeEditor) Undo() bool {
	if len(ce.undoStack) == 0 {
		return false
	}
	cur := codeSnapshot{Text: ce.Text(), CursorLine: ce.CursorLine, CursorCol: ce.CursorCol}
	ce.redoStack = append(ce.redoStack, cur)
	prev := ce.undoStack[len(ce.undoStack)-1]
	ce.undoStack = ce.undoStack[:len(ce.undoStack)-1]
	ce.loadText(prev.Text)
	ce.CursorLine = prev.CursorLine
	ce.CursorCol = prev.CursorCol
	ce.clampCursor()
	ce.HasSel = false
	ce.blinkEpoch = time.Now()
	return true
}

// Redo reapplies an undone state. Returns true if redone.
func (ce *CodeEditor) Redo() bool {
	if len(ce.redoStack) == 0 {
		return false
	}
	cur := codeSnapshot{Text: ce.Text(), CursorLine: ce.CursorLine, CursorCol: ce.CursorCol}
	ce.undoStack = append(ce.undoStack, cur)
	next := ce.redoStack[len(ce.redoStack)-1]
	ce.redoStack = ce.redoStack[:len(ce.redoStack)-1]
	ce.loadText(next.Text)
	ce.CursorLine = next.CursorLine
	ce.CursorCol = next.CursorCol
	ce.clampCursor()
	ce.HasSel = false
	ce.blinkEpoch = time.Now()
	return true
}

func (ce *CodeEditor) CanUndo() bool { return len(ce.undoStack) > 0 }
func (ce *CodeEditor) CanRedo() bool { return len(ce.redoStack) > 0 }

func (ce *CodeEditor) clampCursor() {
	if len(ce.lines) == 0 {
		ce.lines = append(ce.lines, codeLine{})
	}
	if ce.CursorLine < 0 {
		ce.CursorLine = 0
	}
	if ce.CursorLine >= len(ce.lines) {
		ce.CursorLine = len(ce.lines) - 1
	}
	if ce.CursorCol < 0 {
		ce.CursorCol = 0
	}
	if ce.CursorCol > len(ce.lines[ce.CursorLine].Runes) {
		ce.CursorCol = len(ce.lines[ce.CursorLine].Runes)
	}
}

func (ce *CodeEditor) selOrdered() (l0, c0, l1, c1 int) {
	l0, c0 = ce.AnchorLine, ce.AnchorCol
	l1, c1 = ce.CursorLine, ce.CursorCol
	if l0 > l1 || (l0 == l1 && c0 > c1) {
		l0, c0, l1, c1 = l1, c1, l0, c0
	}
	return
}

// HasSelection reports whether a non-empty text range is currently highlighted.
func (ce *CodeEditor) HasSelection() bool {
	return ce.HasSel && (ce.AnchorLine != ce.CursorLine || ce.AnchorCol != ce.CursorCol)
}

// SelectedText returns the currently highlighted text, or "" if no selection.
func (ce *CodeEditor) SelectedText() string {
	if !ce.HasSel || (ce.AnchorLine == ce.CursorLine && ce.AnchorCol == ce.CursorCol) {
		return ""
	}
	l0, c0, l1, c1 := ce.selOrdered()
	if l0 == l1 {
		return string(ce.lines[l0].Runes[c0:c1])
	}
	var b strings.Builder
	b.WriteString(string(ce.lines[l0].Runes[c0:]))
	for i := l0 + 1; i < l1; i++ {
		b.WriteByte('\n')
		b.WriteString(ce.lines[i].Str)
	}
	b.WriteByte('\n')
	b.WriteString(string(ce.lines[l1].Runes[:c1]))
	return b.String()
}

func (ce *CodeEditor) deleteSelection() bool {
	if !ce.HasSel || (ce.AnchorLine == ce.CursorLine && ce.AnchorCol == ce.CursorCol) {
		ce.HasSel = false
		return false
	}
	l0, c0, l1, c1 := ce.selOrdered()
	if l0 == l1 {
		r := ce.lines[l0].Runes
		ce.lines[l0].Runes = append(r[:c0], r[c1:]...)
		ce.retokenize(l0)
	} else {
		head := ce.lines[l0].Runes[:c0]
		tail := ce.lines[l1].Runes[c1:]
		merged := make([]rune, len(head)+len(tail))
		copy(merged, head)
		copy(merged[len(head):], tail)
		ce.lines[l0].Runes = merged
		ce.lines = append(ce.lines[:l0+1], ce.lines[l1+1:]...)
		ce.retokenize(l0)
	}
	ce.CursorLine = l0
	ce.CursorCol = c0
	ce.HasSel = false
	return true
}

func (ce *CodeEditor) insertText(s string) {
	if s == "" {
		return
	}
	if strings.IndexByte(s, '\n') < 0 {
		s = strings.TrimSuffix(s, "\r")
		cur := &ce.lines[ce.CursorLine]
		ins := []rune(s)
		cur.Runes = append(cur.Runes[:ce.CursorCol], append(ins, cur.Runes[ce.CursorCol:]...)...)
		ce.CursorCol += len(ins)
		ce.retokenize(ce.CursorLine)
		return
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	parts := strings.Split(s, "\n")
	cur := &ce.lines[ce.CursorLine]
	if len(parts) == 1 {
		ins := []rune(parts[0])
		cur.Runes = append(cur.Runes[:ce.CursorCol], append(ins, cur.Runes[ce.CursorCol:]...)...)
		ce.CursorCol += len(ins)
		ce.retokenize(ce.CursorLine)
		return
	}
	tail := append([]rune(nil), cur.Runes[ce.CursorCol:]...)
	cur.Runes = append(cur.Runes[:ce.CursorCol], []rune(parts[0])...)
	ce.retokenize(ce.CursorLine)

	added := make([]codeLine, len(parts)-1)
	for i := 1; i < len(parts); i++ {
		rs := []rune(parts[i])
		if i == len(parts)-1 {
			rs = append(rs, tail...)
		}
		str := string(rs)
		added[i-1] = codeLine{Runes: rs, Str: str, Tokens: ceTokenizeLine(ce.Lang, str)}
	}
	idx := ce.CursorLine + 1
	ce.lines = append(ce.lines[:idx], append(added, ce.lines[idx:]...)...)
	ce.CursorLine += len(parts) - 1
	ce.CursorCol = len([]rune(parts[len(parts)-1]))
}

// Copy copies the active selection (or current line if none) to the OS clipboard.
func (ce *CodeEditor) Copy(in *core.InputSnapshot) bool {
	if ce == nil || in == nil || in.ClipboardSet == nil {
		return false
	}
	ce.clampCursor()
	sel := ce.SelectedText()
	if sel == "" {
		sel = ce.lines[ce.CursorLine].Str
	}
	in.ClipboardSet(sel)
	return true
}

// Cut copies selection to clipboard and removes it (with undo snapshot).
func (ce *CodeEditor) Cut(in *core.InputSnapshot) bool {
	if !ce.HasSel || ce.SelectedText() == "" {
		return false
	}
	ce.Copy(in)
	ce.pushUndo()
	ce.deleteSelection()
	ce.blinkEpoch = time.Now()
	return true
}

// Paste inserts OS clipboard text at the cursor (replacing selection if any).
func (ce *CodeEditor) Paste(in *core.InputSnapshot) bool {
	if in == nil || in.ClipboardGet == nil {
		return false
	}
	txt := in.ClipboardGet()
	if txt == "" {
		return false
	}
	ce.pushUndo()
	ce.deleteSelection()
	ce.insertText(txt)
	ce.blinkEpoch = time.Now()
	return true
}

func (ce *CodeEditor) retokenize(idx int) {
	if idx < 0 || idx >= len(ce.lines) {
		return
	}
	ln := &ce.lines[idx]
	ln.Str = string(ln.Runes)
	ln.Tokens = ceTokenizeLine(ce.Lang, ln.Str)
	ln.HasTab = strings.IndexByte(ln.Str, '\t') >= 0
	ln.WidthScale = 0
}

func (ce *CodeEditor) hitTest(r core.Rect, mx, my, scale float32) (int, int) {
	gutterW := float32(44)
	relY := my - (r.Y + 8 - ce.Scroll.OffsetY)
	ln := max(int(relY/ce.LineH), 0)
	if ln >= len(ce.lines) {
		ln = len(ce.lines) - 1
	}
	charW := ce.charWidth(scale)
	relX := mx - (r.X + 2 + gutterW + 10)
	col := ce.runeColFromVisual(ce.lines[ln].Runes, relX, charW)
	return ln, col
}

// Update handles focus, click/drag selection, keyboard editing, clipboard, undo/redo, and scrolling.
// Returns (changed, redraw).
func (ce *CodeEditor) Update(r core.Rect, in *core.InputSnapshot, scale float32) (bool, bool) {
	if ce == nil || in == nil {
		return false, false
	}
	ce.ensureScroll()
	ce.clampCursor()
	changed := false
	redraw := false

	ce.Scroll.ContentHeight = float32(len(ce.lines))*ce.LineH + 24
	if ce.Scroll.Update(r, in, 1.0) {
		redraw = true
	}

	mx, my := float32(in.MouseX), float32(in.MouseY)
	contentR := ce.Scroll.ClipRect(r)
	if in.JustPressed() {
		if r.Contains(mx, my) {
			ce.Focused = true
			ce.blinkEpoch = time.Now()
			if contentR.Contains(mx, my) {
				ln, col := ce.hitTest(r, mx, my, scale)
				if (in.Mods & core.ModShift) != 0 {
					if !ce.HasSel {
						ce.AnchorLine, ce.AnchorCol = ce.CursorLine, ce.CursorCol
						ce.HasSel = true
					}
					ce.CursorLine, ce.CursorCol = ln, col
				} else {
					ce.CursorLine, ce.CursorCol = ln, col
					ce.AnchorLine, ce.AnchorCol = ln, col
					ce.HasSel = false
					ce.dragging = true
				}
			}
			redraw = true
		} else if ce.Focused {
			ce.Focused = false
			ce.dragging = false
			redraw = true
		}
	}
	if ce.dragging {
		if in.MouseDown {
			ln, col := ce.hitTest(r, mx, my, scale)
			if ln != ce.CursorLine || col != ce.CursorCol {
				ce.CursorLine, ce.CursorCol = ln, col
				ce.HasSel = (ce.AnchorLine != ce.CursorLine || ce.AnchorCol != ce.CursorCol)
				redraw = true
			}
		} else {
			ce.dragging = false
		}
	}

	// Track mouse hover over diagnostic spans without allocating.
	if len(ce.Diagnostics) > 0 && r.Contains(mx, my) {
		ln, col := ce.hitTest(r, mx, my, scale)
		found := -1
		for i := range ce.Diagnostics {
			d := &ce.Diagnostics[i]
			if d.Line != ln || d.Message == "" {
				continue
			}
			end := d.EndCol
			if end <= d.StartCol {
				end = d.StartCol + 1
			}
			if col >= d.StartCol && col <= end {
				found = i
				break
			}
		}
		if found >= 0 {
			if !ce.hoverDiagActive || ce.hoverDiagIdx != found {
				ce.hoverDiagActive = true
				ce.hoverDiagIdx = found
				redraw = true
			}
		} else if ce.hoverDiagActive {
			ce.hoverDiagActive = false
			ce.hoverDiagIdx = -1
			redraw = true
		}
	} else if ce.hoverDiagActive {
		ce.hoverDiagActive = false
		ce.hoverDiagIdx = -1
		redraw = true
	}

	if !ce.Focused {
		ce.preeditText = ""
		return changed, redraw
	}
	if ce.preeditText != in.PreeditUTF8 {
		ce.preeditText = in.PreeditUTF8
		redraw = true
	}

	alt := (in.Mods & core.ModAlt) != 0
	ctrl := (in.Mods & core.ModCtrl) != 0
	super := (in.Mods & core.ModSuper) != 0
	shift := (in.Mods & core.ModShift) != 0
	shortcut := (ctrl || super) && !alt

	// Completion popup trigger (Ctrl+Space)
	if ctrl && (in.KeyPressed == ' ' || in.TextUTF8 == " ") {
		if ce.OnCompletionRequest != nil {
			ce.OnCompletionRequest(ce.CursorLine, ce.CursorCol)
			return false, true
		}
	}

	// Completion popup keyboard handling
	if ce.CompletionOpen && len(ce.Completions) > 0 {
		switch in.KeyPressed {
		case core.KeyDown:
			ce.CompletionIdx = (ce.CompletionIdx + 1) % len(ce.Completions)
			return false, true
		case core.KeyUp:
			ce.CompletionIdx = (ce.CompletionIdx - 1 + len(ce.Completions)) % len(ce.Completions)
			return false, true
		case core.KeyEsc:
			ce.CompletionOpen = false
			return false, true
		case core.KeyEnter, core.KeyTab:
			item := ce.Completions[ce.CompletionIdx]
			ins := item.InsertText
			if ins == "" {
				ins = item.Label
			}
			ce.pushUndo()
			ce.deleteSelection()
			cur := &ce.lines[ce.CursorLine]
			start := ce.CursorCol
			for start > 0 && isIdentRune(cur.Runes[start-1]) {
				start--
			}
			cur.Runes = append(cur.Runes[:start], cur.Runes[ce.CursorCol:]...)
			ce.CursorCol = start
			ce.insertText(ins)
			ce.CompletionOpen = false
			ce.blinkEpoch = time.Now()
			if ce.OnChange != nil {
				ce.OnChange(ce.Text())
			}
			return true, true
		}
	}

	// Ctrl/Cmd shortcuts (A / C / X / V / Z / Y)
	if shortcut && in.KeyPressed != 0 {
		switch in.KeyPressed {
		case 'a', 'A':
			ce.AnchorLine, ce.AnchorCol = 0, 0
			ce.CursorLine = len(ce.lines) - 1
			ce.CursorCol = len(ce.lines[ce.CursorLine].Runes)
			ce.HasSel = true
			return false, true
		case 'c', 'C':
			ce.Copy(in)
			return false, true
		case 'x', 'X':
			if ce.Cut(in) {
				if ce.OnChange != nil {
					ce.OnChange(ce.Text())
				}
				return true, true
			}
			return false, true
		case 'v', 'V':
			if ce.Paste(in) {
				if ce.OnChange != nil {
					ce.OnChange(ce.Text())
				}
				return true, true
			}
			return false, true
		case 'z', 'Z':
			if shift {
				if ce.Redo() {
					if ce.OnChange != nil {
						ce.OnChange(ce.Text())
					}
					return true, true
				}
			} else if ce.Undo() {
				if ce.OnChange != nil {
					ce.OnChange(ce.Text())
				}
				return true, true
			}
			return false, true
		case 'y', 'Y':
			if !shift && ce.Redo() {
				if ce.OnChange != nil {
					ce.OnChange(ce.Text())
				}
				return true, true
			}
			return false, true
		}
	}

	beginNav := func() {
		if shift {
			if !ce.HasSel {
				ce.AnchorLine, ce.AnchorCol = ce.CursorLine, ce.CursorCol
				ce.HasSel = true
			}
		} else {
			ce.HasSel = false
		}
	}

	cur := &ce.lines[ce.CursorLine]
	switch in.KeyPressed {
	case core.KeyEsc:
		ce.Focused = false
		ce.HasSel = false
		return false, true
	case core.KeyLeft:
		beginNav()
		if ce.CursorCol > 0 {
			ce.CursorCol--
		} else if ce.CursorLine > 0 {
			ce.CursorLine--
			ce.CursorCol = len(ce.lines[ce.CursorLine].Runes)
		}
		ce.blinkEpoch = time.Now()
		redraw = true
	case core.KeyRight:
		beginNav()
		if ce.CursorCol < len(cur.Runes) {
			ce.CursorCol++
		} else if ce.CursorLine+1 < len(ce.lines) {
			ce.CursorLine++
			ce.CursorCol = 0
		}
		ce.blinkEpoch = time.Now()
		redraw = true
	case core.KeyUp:
		beginNav()
		if ce.CursorLine > 0 {
			ce.CursorLine--
			if ce.CursorCol > len(ce.lines[ce.CursorLine].Runes) {
				ce.CursorCol = len(ce.lines[ce.CursorLine].Runes)
			}
		}
		ce.blinkEpoch = time.Now()
		redraw = true
	case core.KeyDown:
		beginNav()
		if ce.CursorLine+1 < len(ce.lines) {
			ce.CursorLine++
			if ce.CursorCol > len(ce.lines[ce.CursorLine].Runes) {
				ce.CursorCol = len(ce.lines[ce.CursorLine].Runes)
			}
		}
		ce.blinkEpoch = time.Now()
		redraw = true
	case core.KeyHome:
		beginNav()
		ce.CursorCol = 0
		ce.blinkEpoch = time.Now()
		redraw = true
	case core.KeyEnd:
		beginNav()
		ce.CursorCol = len(cur.Runes)
		ce.blinkEpoch = time.Now()
		redraw = true
	case core.KeyBackspace:
		if !ce.HasSelection() && ce.CursorLine == 0 && ce.CursorCol == 0 {
			break
		}
		ce.pushUndo()
		if ce.deleteSelection() {
			changed, redraw = true, true
		} else if ce.CursorCol > 0 {
			cur.Runes = append(cur.Runes[:ce.CursorCol-1], cur.Runes[ce.CursorCol:]...)
			ce.CursorCol--
			ce.retokenize(ce.CursorLine)
			changed, redraw = true, true
		} else if ce.CursorLine > 0 {
			prevLen := len(ce.lines[ce.CursorLine-1].Runes)
			ce.lines[ce.CursorLine-1].Runes = append(ce.lines[ce.CursorLine-1].Runes, cur.Runes...)
			ce.lines = append(ce.lines[:ce.CursorLine], ce.lines[ce.CursorLine+1:]...)
			ce.CursorLine--
			ce.CursorCol = prevLen
			ce.retokenize(ce.CursorLine)
			changed, redraw = true, true
		}
		ce.blinkEpoch = time.Now()
	case core.KeyDelete:
		if !ce.HasSelection() && ce.CursorLine == len(ce.lines)-1 && ce.CursorCol >= len(cur.Runes) {
			break
		}
		ce.pushUndo()
		if ce.deleteSelection() {
			changed, redraw = true, true
		} else if ce.CursorCol < len(cur.Runes) {
			cur.Runes = append(cur.Runes[:ce.CursorCol], cur.Runes[ce.CursorCol+1:]...)
			ce.retokenize(ce.CursorLine)
			changed, redraw = true, true
		} else if ce.CursorLine+1 < len(ce.lines) {
			cur.Runes = append(cur.Runes, ce.lines[ce.CursorLine+1].Runes...)
			ce.lines = append(ce.lines[:ce.CursorLine+1], ce.lines[ce.CursorLine+2:]...)
			ce.retokenize(ce.CursorLine)
			changed, redraw = true, true
		}
		ce.blinkEpoch = time.Now()
	case core.KeyEnter:
		ce.pushUndo()
		ce.deleteSelection()
		cur = &ce.lines[ce.CursorLine]
		var indent []rune
		for i := 0; i < ce.CursorCol && i < len(cur.Runes); i++ {
			ch := cur.Runes[i]
			if ch == ' ' || ch == '\t' {
				indent = append(indent, ch)
			} else {
				break
			}
		}
		tail := make([]rune, len(indent)+len(cur.Runes)-ce.CursorCol)
		copy(tail, indent)
		copy(tail[len(indent):], cur.Runes[ce.CursorCol:])
		cur.Runes = cur.Runes[:ce.CursorCol]
		ce.retokenize(ce.CursorLine)

		newLine := codeLine{Runes: tail}
		ce.lines = append(ce.lines, codeLine{})
		copy(ce.lines[ce.CursorLine+2:], ce.lines[ce.CursorLine+1:])
		ce.lines[ce.CursorLine+1] = newLine
		ce.CursorLine++
		ce.CursorCol = len(indent)
		ce.retokenize(ce.CursorLine)
		ce.blinkEpoch = time.Now()
		changed, redraw = true, true
	case core.KeyTab:
		ce.pushUndo()
		ce.deleteSelection()
		cur = &ce.lines[ce.CursorLine]
		tabN := ce.tabSize()
		var spBuf [16]rune
		spaces := spBuf[:min(tabN, len(spBuf))]
		if tabN > len(spBuf) {
			spaces = make([]rune, tabN)
		}
		for i := range spaces {
			spaces[i] = ' '
		}
		cur.Runes = append(cur.Runes[:ce.CursorCol], append(spaces, cur.Runes[ce.CursorCol:]...)...)
		ce.CursorCol += len(spaces)
		ce.retokenize(ce.CursorLine)
		ce.blinkEpoch = time.Now()
		changed, redraw = true, true
	}

	if in.TextUTF8 != "" && !shortcut {
		ce.pushUndo()
		ce.deleteSelection()
		ce.insertText(in.TextUTF8)
		ce.blinkEpoch = time.Now()
		changed, redraw = true, true
	}

	if changed && ce.OnChange != nil {
		ce.OnChange(ce.Text())
	}

	return changed, redraw
}

// StepAnim advances inertial scroll animation.
func (ce *CodeEditor) StepAnim(r core.Rect, dt float32) bool {
	if ce == nil || ce.Scroll == nil {
		return false
	}
	return ce.Scroll.StepAnim(r.H, dt)
}

// Draw renders line numbers, selection highlights, syntax-highlighted code lines, and caret.
func (ce *CodeEditor) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) {
	if ce == nil || u == nil {
		return
	}
	th = core.ResolveTheme(th)
	if accent == 0 {
		accent = th.Accent
	}
	bg := th.EditorBg
	gutterBg := th.EditorGutter
	activeLineBg := th.EditorActiveLine
	bdr := th.Border
	bw := float32(1.0)
	if ce.Focused {
		bdr = accent
		bw = 1.5
	}
	u.Rect(r.X, r.Y, r.W, r.H, bg, bg, bdr, 8, bw)

	ce.ensureScroll()
	gutterW := float32(44)
	inner := core.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}
	ce.Scroll.ContentHeight = float32(len(ce.lines))*ce.LineH + 24
	ce.Scroll.Begin(u, inner, true)

	u.Rect(inner.X, inner.Y, gutterW, inner.H, gutterBg, gutterBg, 0, 8, 0)
	u.Rect(inner.X+gutterW, inner.Y, 1, inner.H, th.Border, th.Border, 0, 0, 0)

	startY := inner.Y + 8 - ce.Scroll.OffsetY
	firstVis := max(int((ce.Scroll.OffsetY-8)/ce.LineH), 0)
	lastVis := min(firstVis+int(inner.H/ce.LineH)+3, len(ce.lines))

	charW := ce.charWidth(u.Scale)

	sl0, sc0, sl1, sc1 := ce.selOrdered()
	selCol := core.WithAlpha(accent, 82)

	for i := firstVis; i < lastVis; i++ {
		ln := &ce.lines[i]
		ly := startY + float32(i)*ce.LineH
		if ce.Focused && i == ce.CursorLine {
			u.Rect(inner.X+gutterW+1, ly-1, inner.W-gutterW-ce.Scroll.ScrollbarW-8, ce.LineH, activeLineBg, activeLineBg, 0, 3, 0)
		}

		// Selection highlight rect
		if ce.HasSel && i >= sl0 && i <= sl1 {
			cStart := 0
			cEnd := len(ln.Runes)
			if i == sl0 {
				cStart = sc0
			}
			if i == sl1 {
				cEnd = sc1
			}
			if cEnd > cStart || (i < sl1) {
				vStart := ce.visualCol(ln.Runes, cStart)
				vEnd := ce.visualCol(ln.Runes, cEnd)
				sx := inner.X + gutterW + 10 + float32(vStart)*charW
				sw := float32(vEnd-vStart) * charW
				if i < sl1 && sw < charW {
					sw = charW
				}
				u.Rect(sx, ly, sw, ce.LineH-1, selCol, selCol, 0, 3, 0)
			}
		}

		// Line number
		numStr := ce.sb.Reset().Int(i + 1).StringUnsafe()
		numCol := th.TextMuted
		if ce.Focused && i == ce.CursorLine {
			numCol = accent
		}
		nw := ce.lineNumWidth(i+1, numStr, u.Scale)
		u.Text(inner.X+gutterW-nw-8, ly+3, core.FontMono, 11, numCol, numStr)

		// Gutter diagnostic indicator (highest severity on this line)
		if len(ce.Diagnostics) > 0 {
			var worst EditorDiagSeverity
			for di := range ce.Diagnostics {
				d := &ce.Diagnostics[di]
				if d.Line != i {
					continue
				}
				if worst == 0 || d.Severity < worst {
					worst = d.Severity
				}
			}
			if worst != 0 {
				dc := diagColor(worst, th)
				u.Rect(inner.X+4, ly+ce.LineH*0.5-2, 4, 4, dc, dc, 0, 2, 0)
			}
		}

		// Syntax-highlighted tokens with cached widths and tab-stop expansion
		tx := inner.X + gutterW + 10
		ce.ensureLineTokWidths(ln, u.Scale)
		if !ln.HasTab {
			for ti := range ln.Tokens {
				tok := &ln.Tokens[ti]
				u.Text(tx, ly+2, core.FontMono, ce.FontSize, tokenColor(tok.Kind, th), tok.Text)
				tx += ln.TokWidths[ti]
			}
		} else {
			vcol := 0
			tabSz := ce.tabSize()
			for ti := range ln.Tokens {
				tok := &ln.Tokens[ti]
				col := tokenColor(tok.Kind, th)
				s := tok.Text
				segStart := 0
				for p := 0; p < len(s); p++ {
					if s[p] == '\t' {
						if p > segStart {
							seg := s[segStart:p]
							u.Text(tx, ly+2, core.FontMono, ce.FontSize, col, seg)
							tw, _ := render.MeasureText(seg, core.FontMono, ce.FontSize, u.Scale)
							tx += tw
							vcol += utf8.RuneCountInString(seg)
						}
						spaces := tabSz - (vcol % tabSz)
						vcol += spaces
						tx += float32(spaces) * charW
						segStart = p + 1
					}
				}
				if segStart < len(s) {
					seg := s[segStart:]
					u.Text(tx, ly+2, core.FontMono, ce.FontSize, col, seg)
					tw, _ := render.MeasureText(seg, core.FontMono, ce.FontSize, u.Scale)
					tx += tw
					vcol += utf8.RuneCountInString(seg)
				}
			}
		}

		// Inline wavy underlines for diagnostics on this line
		if len(ce.Diagnostics) > 0 {
			maxX := inner.X + inner.W - ce.Scroll.ScrollbarW - 6
			for di := range ce.Diagnostics {
				d := &ce.Diagnostics[di]
				if d.Line != i {
					continue
				}
				sc := max(d.StartCol, 0)
				ec := d.EndCol
				if ec <= sc {
					ec = sc + 1
				}
				v0 := ce.visualCol(ce.lines[i].Runes, sc)
				v1 := ce.visualCol(ce.lines[i].Runes, ec)
				ux0 := inner.X + gutterW + 10 + float32(v0)*charW
				ux1 := inner.X + gutterW + 10 + float32(v1)*charW
				if ux1-ux0 < charW {
					ux1 = ux0 + charW
				}
				if ux0 >= maxX {
					continue
				}
				if ux1 > maxX {
					ux1 = maxX
				}
				uy := ly + ce.LineH - 2
				dc := diagColor(d.Severity, th)
				const step = float32(4.0)
				const amp = float32(1.4)
				dir := float32(1.0)
				for x := ux0; x < ux1; x += step {
					nx := min(x+step, ux1)
					u.Line(x, uy+dir*amp, nx, uy-dir*amp, 1.15, dc)
					dir = -dir
				}
			}
		}

		// Caret & IME preedit text
		if ce.Focused && i == ce.CursorLine {
			cx := inner.X + gutterW + 10 + float32(ce.visualCol(ce.lines[i].Runes, ce.CursorCol))*charW
			ce.lastCaretRect = core.Rect{X: cx, Y: ly, W: 2, H: ce.LineH}
			if ce.preeditText != "" {
				pw, _ := render.MeasureText(ce.preeditText, core.FontMono, ce.FontSize, u.Scale)
				u.Rect(cx, ly+1, pw, ce.LineH-2, th.Elevated, th.Elevated, 0, 2, 0)
				u.Text(cx, ly+2, core.FontMono, ce.FontSize, th.TextPrimary, ce.preeditText)
				u.Line(cx, ly+ce.LineH-2, cx+pw, ly+ce.LineH-2, 1.5, accent)
				cx += pw
			}
			if (int(time.Since(ce.blinkEpoch).Milliseconds()/530) % 2) == 0 {
				u.Rect(cx, ly+1, 2, ce.LineH-3, accent, accent, 0, 1, 0)
			}
		}
	}

	ce.Scroll.End(u, th, inner, accent)

	// LSP hover tooltip (zero allocations via IndexByte line scan)
	tipText := ce.HoverText
	tipLine := ce.HoverLine
	tipCol := ce.HoverCol
	tipBorder := th.Border
	if tipText == "" && ce.hoverDiagActive && ce.hoverDiagIdx >= 0 && ce.hoverDiagIdx < len(ce.Diagnostics) {
		d := &ce.Diagnostics[ce.hoverDiagIdx]
		tipText = d.Message
		tipLine = d.Line
		tipCol = d.StartCol
		tipBorder = diagColor(d.Severity, th)
	}
	if tipText != "" {
		ce.drawHoverTooltip(u, th, r, inner, gutterW, startY, charW, tipText, tipLine, tipCol, tipBorder)
	}

	// LSP completion popup
	if ce.CompletionOpen && len(ce.Completions) > 0 {
		ce.drawCompletionPopup(u, th, r, inner, gutterW, startY, charW, accent)
	}
}

func (ce *CodeEditor) drawHoverTooltip(u *render.UIBuilder, th *core.ThemePalette, r, inner core.Rect, gutterW, startY, charW float32, text string, line, col int, border uint32) {
	const lineH = float32(16)
	const padX = float32(10)
	const padY = float32(7)
	maxW := float32(0)
	lines := 0
	rem := text
	for rem != "" && lines < 6 {
		seg := rem
		if nl := strings.IndexByte(rem, '\n'); nl >= 0 {
			seg = rem[:nl]
			rem = rem[nl+1:]
		} else {
			rem = ""
		}
		w, _ := render.MeasureText(seg, core.FontMono, 11, u.Scale)
		if w > maxW {
			maxW = w
		}
		lines++
	}
	if lines == 0 {
		return
	}
	boxW := min(max(maxW+padX*2, 120), r.W-16)
	boxH := float32(lines)*lineH + padY*2
	ax := inner.X + gutterW + 10
	if line >= 0 && line < len(ce.lines) {
		ax += float32(ce.visualCol(ce.lines[line].Runes, col)) * charW
	}
	ay := startY + float32(line)*ce.LineH - boxH - 4
	if ay < r.Y+4 {
		ay = startY + float32(line+1)*ce.LineH + 4
	}
	if ax+boxW > r.X+r.W-6 {
		ax = r.X + r.W - boxW - 6
	}
	if ax < r.X+6 {
		ax = r.X + 6
	}
	if ay+boxH > r.Y+r.H-6 {
		ay = r.Y + r.H - boxH - 6
	}
	u.Shadow(ax, ay+2, boxW, boxH, 6, 10, th.ShadowColor)
	u.Rect(ax, ay, boxW, boxH, th.Elevated, th.Elevated, border, 6, 1.0)
	u.PushClip(ax+padX, ay+padY, boxW-padX*2, boxH-padY*2)
	rem = text
	y := ay + padY
	for i := 0; i < lines && rem != ""; i++ {
		seg := rem
		if nl := strings.IndexByte(rem, '\n'); nl >= 0 {
			seg = rem[:nl]
			rem = rem[nl+1:]
		} else {
			rem = ""
		}
		u.Text(ax+padX, y+1, core.FontMono, 11, th.TextPrimary, seg)
		y += lineH
	}
	u.PopClip()
}

func (ce *CodeEditor) drawCompletionPopup(u *render.UIBuilder, th *core.ThemePalette, r, inner core.Rect, gutterW, startY, charW float32, accent uint32) {
	maxShow := min(len(ce.Completions), 6)
	startIdx := 0
	if ce.CompletionIdx >= maxShow {
		startIdx = ce.CompletionIdx - maxShow + 1
	}
	const itemH = float32(22)
	const pad = float32(4)
	boxW := min(float32(280), r.W-16)
	boxH := float32(maxShow)*itemH + pad*2
	ax := inner.X + gutterW + 10
	if ce.CursorLine >= 0 && ce.CursorLine < len(ce.lines) {
		ax += float32(ce.visualCol(ce.lines[ce.CursorLine].Runes, ce.CursorCol)) * charW
	}
	ay := startY + float32(ce.CursorLine+1)*ce.LineH + 2
	if ay+boxH > r.Y+r.H-4 {
		ay = startY + float32(ce.CursorLine)*ce.LineH - boxH - 2
	}
	if ax+boxW > r.X+r.W-6 {
		ax = r.X + r.W - boxW - 6
	}
	if ax < r.X+6 {
		ax = r.X + 6
	}
	if ay < r.Y+4 {
		ay = r.Y + 4
	}
	u.Shadow(ax, ay+3, boxW, boxH, 6, 12, th.ShadowColor)
	u.Rect(ax, ay, boxW, boxH, th.Elevated, th.Elevated, th.Border, 6, 1.0)
	for i := range maxShow {
		idx := startIdx + i
		if idx >= len(ce.Completions) {
			break
		}
		item := ce.Completions[idx]
		iy := ay + pad + float32(i)*itemH
		fg := th.TextPrimary
		detCol := th.TextMuted
		if idx == ce.CompletionIdx {
			u.Rect(ax+pad, iy, boxW-pad*2, itemH, th.AccentFill, th.AccentFill, 0, 4, 0)
			fg = th.AccentText
			detCol = th.AccentText
		}
		lw, _ := render.MeasureText(item.Label, core.FontMono, 11, u.Scale)
		u.Text(ax+pad+8, iy+4, core.FontMono, 11, fg, item.Label)
		if item.Detail != "" && lw+36 < boxW {
			avail := boxW - pad*2 - lw - 20
			if avail > 24 {
				dw, _ := render.MeasureText(item.Detail, core.FontMono, 10, u.Scale)
				dx := ax + boxW - pad - 8 - min(dw, avail)
				u.PushClip(ax+pad+14+lw, iy, avail, itemH)
				u.Text(dx, iy+5, core.FontMono, 10, detCol, item.Detail)
				u.PopClip()
			}
		}
	}
}

func diagColor(sev EditorDiagSeverity, th *core.ThemePalette) uint32 {
	switch sev {
	case DiagError:
		return th.Danger
	case DiagWarning:
		return th.Warning
	default:
		return th.Info
	}
}

func isIdentRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_'
}

func tokenColor(k tokenKind, th *core.ThemePalette) uint32 {
	switch k {
	case tokKeyword:
		return th.SyntaxKeyword
	case tokType:
		return th.SyntaxType
	case tokString:
		return th.SyntaxString
	case tokComment:
		return th.SyntaxComment
	case tokNumber:
		return th.SyntaxNumber
	default:
		return th.SyntaxPlain
	}
}

func ceTokenizeLine(lang, line string) []codeToken {
	var toks []codeToken
	n := len(line)
	i := 0
	for i < n {
		if (i+1 < n && line[i] == '/' && line[i+1] == '/') || (lang == "sql" && i+1 < n && line[i] == '-' && line[i+1] == '-') {
			toks = append(toks, codeToken{Kind: tokComment, Text: line[i:]})
			break
		}
		if line[i] == '"' || line[i] == '\'' || line[i] == '`' {
			q := line[i]
			j := i + 1
			for j < n && line[j] != q {
				if line[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				j++
			}
			if j < n {
				j++
			}
			toks = append(toks, codeToken{Kind: tokString, Text: line[i:j]})
			i = j
			continue
		}
		if line[i] >= '0' && line[i] <= '9' {
			j := i + 1
			for j < n && ((line[j] >= '0' && line[j] <= '9') || line[j] == '.' || line[j] == 'x' || line[j] == 'X' || (line[j] >= 'a' && line[j] <= 'f') || (line[j] >= 'A' && line[j] <= 'F')) {
				j++
			}
			toks = append(toks, codeToken{Kind: tokNumber, Text: line[i:j]})
			i = j
			continue
		}
		if isIdentStart(line[i]) {
			j := i + 1
			for j < n && isIdentPart(line[j]) {
				j++
			}
			word := line[i:j]
			kind := tokPlain
			if isCodeKeyword(word) {
				kind = tokKeyword
			} else if isCodeType(word) {
				kind = tokType
			}
			toks = append(toks, codeToken{Kind: kind, Text: word})
			i = j
			continue
		}
		j := i + 1
		for j < n && !isIdentStart(line[j]) && !(line[j] >= '0' && line[j] <= '9') && line[j] != '"' && line[j] != '\'' && line[j] != '`' && !(line[j] == '/' && j+1 < n && line[j+1] == '/') {
			j++
		}
		toks = append(toks, codeToken{Kind: tokPlain, Text: line[i:j]})
		i = j
	}
	return toks
}

func isIdentStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

func isCodeKeyword(w string) bool {
	switch w {
	case "package", "import", "func", "return", "type", "struct", "interface", "if", "else",
		"for", "range", "switch", "case", "default", "var", "const", "defer", "go", "break",
		"continue", "static", "void", "sizeof", "typedef", "let", "function", "async", "await",
		"SELECT", "FROM", "WHERE", "ORDER", "BY":
		return true
	}
	return false
}

func isCodeType(w string) bool {
	switch w {
	case "string", "int", "int32", "int64", "uint32", "uint64", "float32", "float64", "bool",
		"byte", "rune", "error", "nil", "true", "false", "Context", "Config", "Rect", "UIBuilder":
		return true
	}
	return false
}
