package widgets

import (
	"time"
	"unicode/utf8"
)

const (
	textUndoMaxEntries   = 100
	textUndoCoalesceWait = 1500 * time.Millisecond
)

type textEditKind uint8

const (
	textEditNone textEditKind = iota
	textEditInsertWord
	textEditInsertSpace
	textEditDeleteBackWord
	textEditDeleteBackSpace
	textEditDeleteFwdWord
	textEditDeleteFwdSpace
	textEditDiscrete
)

type textUndoSnapshot struct {
	text      string
	cursor    int
	selAnchor int
}

type textUndoHistory struct {
	undo       []textUndoSnapshot
	redo       []textUndoSnapshot
	lastKind   textEditKind
	lastCursor int
	lastLen    int
	lastText   string
	lastTime   time.Time
}

func clampTextPos(pos, n int) int {
	if pos < 0 {
		return 0
	}
	if pos > n {
		return n
	}
	return pos
}

func runesEqualString(runes []rune, s string) bool {
	i := 0
	for _, want := range runes {
		if i >= len(s) {
			return false
		}
		got, size := utf8.DecodeRuneInString(s[i:])
		if got != want {
			return false
		}
		i += size
	}
	return i == len(s)
}

func pushBoundedSnapshot(stack []textUndoSnapshot, snap textUndoSnapshot) []textUndoSnapshot {
	if len(stack) >= textUndoMaxEntries {
		copy(stack, stack[1:])
		stack[len(stack)-1] = snap
		return stack
	}
	return append(stack, snap)
}

func (h *textUndoHistory) clear() {
	if len(h.undo) == 0 && len(h.redo) == 0 && h.lastKind == textEditNone && h.lastText == "" {
		return
	}
	clear(h.undo)
	h.undo = h.undo[:0]
	clear(h.redo)
	h.redo = h.redo[:0]
	h.lastKind = textEditNone
	h.lastCursor = 0
	h.lastLen = 0
	h.lastText = ""
	h.lastTime = time.Time{}
}

func (h *textUndoHistory) breakCoalesce() {
	h.lastKind = textEditNone
	h.lastText = ""
}

func (h *textUndoHistory) canUndo() bool {
	return len(h.undo) > 0
}

func (h *textUndoHistory) canRedo() bool {
	return len(h.redo) > 0
}

func (h *textUndoHistory) canCoalesce(kind textEditKind, runes []rune, cursor, selAnchor int, now time.Time) bool {
	if kind == textEditDiscrete || kind == textEditNone {
		return false
	}
	if len(h.undo) == 0 || len(h.redo) != 0 {
		return false
	}
	if cursor != selAnchor || cursor != h.lastCursor {
		return false
	}
	if len(runes) != h.lastLen || !runesEqualString(runes, h.lastText) {
		return false
	}
	if now.Sub(h.lastTime) > textUndoCoalesceWait {
		return false
	}
	return kind == h.lastKind || (h.lastKind == textEditInsertSpace && kind == textEditInsertWord)
}

func (h *textUndoHistory) recordBeforeEdit(kind textEditKind, runes []rune, cursor, selAnchor int, now time.Time) {
	n := len(runes)
	cursor = clampTextPos(cursor, n)
	selAnchor = clampTextPos(selAnchor, n)
	if !h.canCoalesce(kind, runes, cursor, selAnchor, now) {
		h.undo = pushBoundedSnapshot(h.undo, textUndoSnapshot{
			text:      string(runes),
			cursor:    cursor,
			selAnchor: selAnchor,
		})
	}
	if len(h.redo) > 0 {
		clear(h.redo)
		h.redo = h.redo[:0]
	}
}

func (h *textUndoHistory) commitAfterEdit(kind textEditKind, runes []rune, cursor int, now time.Time) {
	if kind == textEditDiscrete || kind == textEditNone {
		h.breakCoalesce()
		return
	}
	h.lastKind = kind
	h.lastCursor = clampTextPos(cursor, len(runes))
	h.lastLen = len(runes)
	h.lastText = string(runes)
	h.lastTime = now
}

func (h *textUndoHistory) undoStep(runes []rune, cursor, selAnchor int) (textUndoSnapshot, bool) {
	if len(h.undo) == 0 {
		return textUndoSnapshot{}, false
	}
	idx := len(h.undo) - 1
	prev := h.undo[idx]
	h.undo[idx] = textUndoSnapshot{}
	h.undo = h.undo[:idx]

	n := len(runes)
	h.redo = pushBoundedSnapshot(h.redo, textUndoSnapshot{
		text:      string(runes),
		cursor:    clampTextPos(cursor, n),
		selAnchor: clampTextPos(selAnchor, n),
	})
	h.breakCoalesce()
	return prev, true
}

func (h *textUndoHistory) redoStep(runes []rune, cursor, selAnchor int) (textUndoSnapshot, bool) {
	if len(h.redo) == 0 {
		return textUndoSnapshot{}, false
	}
	idx := len(h.redo) - 1
	next := h.redo[idx]
	h.redo[idx] = textUndoSnapshot{}
	h.redo = h.redo[:idx]

	n := len(runes)
	h.undo = pushBoundedSnapshot(h.undo, textUndoSnapshot{
		text:      string(runes),
		cursor:    clampTextPos(cursor, n),
		selAnchor: clampTextPos(selAnchor, n),
	})
	h.breakCoalesce()
	return next, true
}

func classifyInsertedRunes(added []rune, hadSelection bool) textEditKind {
	if hadSelection || len(added) != 1 || added[0] == '\n' {
		return textEditDiscrete
	}
	if isWordRune(added[0]) {
		return textEditInsertWord
	}
	return textEditInsertSpace
}
