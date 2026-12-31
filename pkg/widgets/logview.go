package widgets

import (
	"strings"
	"sync"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// LogLevel classifies severity for entries rendered inside LogView.
type LogLevel uint8

const (
	LogInfo LogLevel = iota
	LogWarn
	LogError
)

// LogEntry holds a single log message and its severity level.
type LogEntry struct {
	Level   LogLevel
	Message string
}

// LogView is a thread-safe, virtualized ring-buffer log viewer with
// auto-scroll pause and resume.
type LogView struct {
	mu         sync.Mutex
	entries    []LogEntry
	head       int
	count      int
	capacity   int
	Scroll     *ScrollView
	AutoScroll bool
	RowHeight  float32
	FontSize   int
	userPaused bool
	lastViewH  float32
	tagW       float32
	tagWScale  float32
	tagWFontSz int
}

// NewLogView creates a LogView backed by a fixed-size ring buffer.
// A non-positive capacity defaults to 1024 entries.
func NewLogView(capacity int) *LogView {
	if capacity <= 0 {
		capacity = 1024
	}
	return &LogView{
		entries:    make([]LogEntry, capacity),
		capacity:   capacity,
		Scroll:     NewScrollView(),
		AutoScroll: true,
		RowHeight:  20,
		FontSize:   12,
	}
}

func (lv *LogView) contentHeightLocked() float32 {
	return float32(lv.count)*lv.RowHeight + 8
}

func (lv *LogView) maxScrollLocked(viewH float32) float32 {
	ch := lv.contentHeightLocked()
	if ch <= viewH {
		return 0
	}
	return ch - viewH
}

func (lv *LogView) entryAtLocked(idx int) LogEntry {
	oldest := (lv.head - lv.count + lv.capacity) % lv.capacity
	return lv.entries[(oldest+idx)%lv.capacity]
}

func (lv *LogView) ensureInitLocked() *ScrollView {
	if lv.capacity <= 0 || len(lv.entries) == 0 {
		lv.capacity = 1024
		lv.entries = make([]LogEntry, lv.capacity)
		lv.head = 0
		lv.count = 0
		lv.AutoScroll = true
	}
	if lv.Scroll == nil {
		lv.Scroll = NewScrollView()
	}
	if lv.RowHeight <= 0 {
		lv.RowHeight = 20
	}
	if lv.FontSize <= 0 {
		lv.FontSize = 12
	}
	return lv.Scroll
}

func logInnerRect(r core.Rect) core.Rect {
	w := max(r.W-4, 0)
	h := max(r.H-4, 0)
	return core.Rect{X: r.X + 2, Y: r.Y + 2, W: w, H: h}
}

func sanitizeLogLine(msg string) string {
	needsSanitize := false
	for i := range len(msg) {
		b := msg[i]
		if b < 0x20 || b == 0x7F {
			needsSanitize = true
			break
		}
	}
	if !needsSanitize {
		return msg
	}
	out := make([]rune, 0, len(msg))
	pendingCR := false
	for _, r := range msg {
		switch r {
		case '\r':
			pendingCR = true
		case '\b':
			if !pendingCR && len(out) > 0 {
				out = out[:len(out)-1]
			}
		case '\t':
			if pendingCR {
				out = out[:0]
				pendingCR = false
			}
			spaces := 4 - (len(out) % 4)
			for range spaces {
				out = append(out, ' ')
			}
		default:
			if r < 0x20 || r == 0x7F {
				continue
			}
			if pendingCR {
				out = out[:0]
				pendingCR = false
			}
			out = append(out, r)
		}
	}
	return string(out)
}

// IsAutoScrolling reports whether LogView is currently pinned to follow new lines.
func (lv *LogView) IsAutoScrolling() bool {
	if lv == nil {
		return false
	}
	lv.mu.Lock()
	active := lv.AutoScroll && !lv.userPaused
	lv.mu.Unlock()
	return active
}

// Append writes a log entry into the ring buffer without growing the backing slice.
func (lv *LogView) Append(level LogLevel, msg string) {
	if lv == nil {
		return
	}
	msg = sanitizeLogLine(msg)
	lv.mu.Lock()
	sv := lv.ensureInitLocked()
	lv.entries[lv.head] = LogEntry{Level: level, Message: msg}
	lv.head = (lv.head + 1) % lv.capacity
	if lv.count < lv.capacity {
		lv.count++
	}
	ch := lv.contentHeightLocked()
	sv.ContentHeight = ch
	if lv.AutoScroll && !lv.userPaused && lv.lastViewH > 0 {
		maxY := max(ch-lv.lastViewH, 0)
		sv.OffsetY = maxY
		sv.TargetY = maxY
	}
	lv.mu.Unlock()
}

// Clear empties the ring buffer and resets scroll state.
func (lv *LogView) Clear() {
	if lv == nil {
		return
	}
	lv.mu.Lock()
	sv := lv.ensureInitLocked()
	clear(lv.entries)
	lv.head = 0
	lv.count = 0
	lv.userPaused = false
	sv.ContentHeight = 8
	sv.OffsetY = 0
	sv.TargetY = 0
	lv.mu.Unlock()
}

// Len returns the number of entries currently stored in the ring buffer.
func (lv *LogView) Len() int {
	if lv == nil {
		return 0
	}
	lv.mu.Lock()
	n := lv.count
	lv.mu.Unlock()
	return n
}

// CopyAll copies all buffered entries separated by newlines via in.ClipboardSet.
func (lv *LogView) CopyAll(in *core.InputSnapshot) bool {
	if lv == nil || in == nil || in.ClipboardSet == nil {
		return false
	}
	lv.mu.Lock()
	if lv.count == 0 {
		lv.mu.Unlock()
		return false
	}
	var b strings.Builder
	for i := range lv.count {
		if i > 0 {
			b.WriteByte('\n')
		}
		e := lv.entryAtLocked(i)
		b.WriteString(logLevelTag(e.Level))
		b.WriteByte(' ')
		b.WriteString(e.Message)
	}
	out := b.String()
	lv.mu.Unlock()
	in.ClipboardSet(out)
	return true
}

func (lv *LogView) ensureScroll() *ScrollView {
	return lv.ensureInitLocked()
}

// Update handles wheel/scrollbar/keyboard scrolling, auto-scroll pause/resume, and Ctrl+C copy.
func (lv *LogView) Update(r core.Rect, in *core.InputSnapshot) bool {
	if lv == nil || in == nil {
		return false
	}
	lv.mu.Lock()
	sv := lv.ensureScroll()
	inner := logInnerRect(r)
	lv.lastViewH = inner.H
	sv.ContentHeight = lv.contentHeightLocked()
	maxY := lv.maxScrollLocked(inner.H)
	if lv.AutoScroll && !lv.userPaused {
		sv.OffsetY = maxY
		sv.TargetY = maxY
	}
	wasDragging := sv.dragBar
	prevTarget := sv.TargetY
	scrolled := sv.Update(inner, in, 1.0)
	inside := r.Contains(float32(in.MouseX), float32(in.MouseY))

	keyScrolledUp := false
	keyScrolledDown := false
	if inside && maxY > 0 {
		switch in.KeyPressed {
		case core.KeyUp:
			sv.TargetY = max(sv.TargetY-lv.RowHeight, 0)
			scrolled = true
			keyScrolledUp = true
		case core.KeyHome:
			sv.TargetY = 0
			sv.OffsetY = 0
			scrolled = true
			keyScrolledUp = true
		case core.KeyDown:
			sv.TargetY = min(sv.TargetY+lv.RowHeight, maxY)
			scrolled = true
			keyScrolledDown = true
		case core.KeyEnd:
			sv.TargetY = maxY
			sv.OffsetY = maxY
			scrolled = true
			keyScrolledDown = true
		}
	}

	wheelUp := inside && in.ScrollY < 0
	draggedUp := sv.dragBar && (sv.TargetY < prevTarget || (!wasDragging && sv.TargetY < maxY-4))
	if maxY == 0 {
		lv.userPaused = false
	} else if (wheelUp || draggedUp || keyScrolledUp) && sv.TargetY < maxY-4 {
		lv.userPaused = true
	} else if ((sv.dragBar && !draggedUp) || (inside && in.ScrollY > 0) || keyScrolledDown) && sv.TargetY >= maxY-4 {
		lv.userPaused = false
	}

	shortcut := (in.Mods&(core.ModCtrl|core.ModSuper)) != 0 && (in.Mods&core.ModAlt) == 0
	wantCopy := shortcut && (in.KeyPressed == 'c' || in.KeyPressed == 'C') && inside
	lv.mu.Unlock()

	if wantCopy {
		lv.CopyAll(in)
	}
	return scrolled
}

// StepAnim advances scroll smoothing and keeps auto-scroll pinned when not paused.
func (lv *LogView) StepAnim(r core.Rect, dt float32) bool {
	if lv == nil {
		return false
	}
	lv.mu.Lock()
	sv := lv.ensureScroll()
	inner := logInnerRect(r)
	lv.lastViewH = inner.H
	sv.ContentHeight = lv.contentHeightLocked()
	maxY := lv.maxScrollLocked(inner.H)
	if lv.AutoScroll && !lv.userPaused {
		sv.TargetY = maxY
		sv.OffsetY = maxY
		lv.mu.Unlock()
		return false
	}
	active := sv.StepAnim(inner.H, dt)
	if sv.TargetY >= maxY-4 && sv.OffsetY >= maxY-4 {
		lv.userPaused = false
	}
	lv.mu.Unlock()
	return active
}

// Draw renders only visible log entries using semantic ThemePalette tokens.
func (lv *LogView) Draw(u *render.UIBuilder, th *core.ThemePalette, r core.Rect, accent uint32) {
	if lv == nil || u == nil {
		return
	}
	th = core.ResolveTheme(th)
	if accent == 0 {
		accent = th.Accent
	}

	lv.mu.Lock()
	defer lv.mu.Unlock()

	sv := lv.ensureScroll()
	inner := logInnerRect(r)
	lv.lastViewH = inner.H
	sv.ContentHeight = lv.contentHeightLocked()
	if lv.AutoScroll && !lv.userPaused {
		maxY := lv.maxScrollLocked(inner.H)
		sv.OffsetY = maxY
		sv.TargetY = maxY
	}

	u.Rect(r.X, r.Y, r.W, r.H, th.Sunken, th.Sunken, th.Border, 8, 1.0)
	lv.Scroll.Begin(u, inner, false)

	if lv.count > 0 {
		first := max(int((lv.Scroll.OffsetY-4)/lv.RowHeight), 0)
		last := min(first+int(inner.H/lv.RowHeight)+3, lv.count)
		if lv.tagW <= 0 || lv.tagWScale != u.Scale || lv.tagWFontSz != lv.FontSize {
			lv.tagW, _ = render.MeasureText("[ERR] ", core.FontMono, lv.FontSize, u.Scale)
			lv.tagWScale = u.Scale
			lv.tagWFontSz = lv.FontSize
		}
		tagW := lv.tagW
		rowW := inner.W - lv.Scroll.ScrollbarW - 6
		capN := lv.capacity
		ringIdx := (lv.head - lv.count + capN + first) % capN
		for i := first; i < last; i++ {
			ry := inner.Y + 4 + float32(i)*lv.RowHeight - lv.Scroll.OffsetY
			if i%2 == 1 {
				u.Rect(inner.X+2, ry, rowW, lv.RowHeight, th.SurfaceSub, th.SurfaceSub, 0, 0, 0)
			}
			e := lv.entries[ringIdx]
			ringIdx++
			if ringIdx >= capN {
				ringIdx = 0
			}
			tag := logLevelTag(e.Level)
			tagCol := logLevelColor(e.Level, th)
			msgCol := th.TextSecondary
			if e.Level == LogError {
				msgCol = th.Danger
			} else if e.Level == LogWarn {
				msgCol = th.Warning
			}
			u.Text(inner.X+8, ry+3, core.FontMono, lv.FontSize, tagCol, tag)
			u.Text(inner.X+8+tagW, ry+3, core.FontMono, lv.FontSize, msgCol, e.Message)
		}
	}

	lv.Scroll.End(u, th, inner, accent)
}

func logLevelTag(lvl LogLevel) string {
	switch lvl {
	case LogWarn:
		return "[WRN]"
	case LogError:
		return "[ERR]"
	default:
		return "[INF]"
	}
}

func logLevelColor(lvl LogLevel, th *core.ThemePalette) uint32 {
	switch lvl {
	case LogWarn:
		return th.Warning
	case LogError:
		return th.Danger
	default:
		return th.TextMuted
	}
}
