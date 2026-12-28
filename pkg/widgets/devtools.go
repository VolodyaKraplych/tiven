package widgets

import (
	"fmt"
	"runtime"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/i18n"
	"github.com/VolodyaKraplych/tiven/pkg/remote"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

// TimeTravelFrames is the fixed capacity of the lazily allocated DevTools ring buffer.
const TimeTravelFrames = 120

// RecordedFrame stores a single captured DrawCmd buffer and metadata for replay/export.
type RecordedFrame struct {
	FrameID uint64
	Width   float32
	Height  float32
	Scale   float32
	FrameMs float32
	Cmds    []render.DrawCmd
	Text    []byte
}

// TimeTravelRecorder is a 120-frame ring buffer storing reusable slices.
type TimeTravelRecorder struct {
	frames [TimeTravelFrames]RecordedFrame
	head   int // next slot to write
	count  int // number of valid frames (0..TimeTravelFrames)
	nextID uint64
}

// Len returns the number of valid captured frames currently stored.
func (tr *TimeTravelRecorder) Len() int {
	if tr == nil {
		return 0
	}
	return tr.count
}

// Cap returns the maximum ring buffer capacity.
func (tr *TimeTravelRecorder) Cap() int { return TimeTravelFrames }

// NextID returns the monotonically increasing ID assigned to the most recent frame.
func (tr *TimeTravelRecorder) NextID() uint64 {
	if tr == nil {
		return 0
	}
	return tr.nextID
}

// Capture copies cmds and text into the next ring slot without allocating after warmup.
func (tr *TimeTravelRecorder) Capture(w, h, scale, frameMs float32, cmds []render.DrawCmd, text []byte) {
	tr.nextID++
	slot := &tr.frames[tr.head]
	slot.FrameID = tr.nextID
	slot.Width = w
	slot.Height = h
	slot.Scale = scale
	slot.FrameMs = frameMs
	slot.Cmds = append(slot.Cmds[:0], cmds...)
	slot.Text = append(slot.Text[:0], text...)
	tr.head = (tr.head + 1) % TimeTravelFrames
	if tr.count < TimeTravelFrames {
		tr.count++
	}
}

// FrameAt returns the frame at chronological index idx (0 = oldest, Count-1 = newest).
func (tr *TimeTravelRecorder) FrameAt(idx int) *RecordedFrame {
	if tr == nil || tr.count == 0 || idx < 0 || idx >= tr.count {
		return nil
	}
	oldest := (tr.head - tr.count + TimeTravelFrames) % TimeTravelFrames
	slotIdx := (oldest + idx) % TimeTravelFrames
	return &tr.frames[slotIdx]
}

// DevToolsOverlay is a zero-allocation F12 desktop profiler overlay showing:
// - 120-frame live frame-time sparkline (min / avg / max ms + FPS)
// - Toggleable Dirty-Rect / Tile Heatmap highlight over the active dirty region
// - Toggleable Flex Layout Inspector wireframe overlay
// - Live Go heap allocations per frame (Allocs/f), HeapAlloc KB, and backend info
// - Lazy 120-frame Time-Travel Debugger (Rec/Pause/Scrub, DrawCmd list, bbox highlight, Export PNG)
type DevToolsOverlay struct {
	Enabled         bool
	Open            bool
	ShowDirty       bool
	ShowFlex        bool
	I18n            *i18n.Bundle
	Recording       bool
	Paused          bool
	ScrubIdx        int
	SelectedCmd     int
	CmdScroll       int
	ExportedPath    string
	exportNoticeTTL float32
	scrubDragging   bool
	tt              *TimeTravelRecorder
	diffCacheValid  bool
	diffCacheScrub  int
	diffCacheNextID uint64
	diffAdded       int
	diffModified    int
	diffRemoved     int
	dirtyToggleSeq  uint32
	frameMs         [120]float32
	head            int
	filled          int
	lastStats       render.FrameStats
	lastAllocs      uint64
	prevMalloc      uint64
	heapKB          uint64
	sampleTick      int
	sb              core.StrBuf
	ms              runtime.MemStats
}

func NewDevToolsOverlay() *DevToolsOverlay {
	return &DevToolsOverlay{Enabled: true, ShowDirty: true, SelectedCmd: -1}
}

func dtLabel(loc *i18n.Bundle, key, fallback string) string {
	if loc != nil {
		if v := loc.T(key); v != "" && v != key {
			return v
		}
	}
	return fallback
}

func (d *DevToolsOverlay) ttExpanded() bool {
	return d.Recording || (d.tt != nil && d.tt.count > 0)
}

// PanelRect returns the active screen rectangle occupied by DevTools, or empty if closed.
func (d *DevToolsOverlay) PanelRect(w, h float32) core.Rect {
	if d == nil || !d.Enabled || !d.Open {
		return core.Rect{}
	}
	return d.panelRect(w, h)
}

func (d *DevToolsOverlay) panelRect(w, h float32) core.Rect {
	pw := float32(316)
	ph := float32(236)
	if d.ttExpanded() {
		pw = 340
		ph = 396
	}
	px := w - pw - 14
	py := h - ph - 14
	if px < 10 {
		px = 10
	}
	if py < 10 {
		py = 10
	}
	return core.Rect{X: px, Y: py, W: pw, H: ph}
}

// CaptureFrame records the frame into the 120-frame ring buffer when DevTools is open,
// recording is enabled, and playback is not paused. Zero allocations when inactive.
func (d *DevToolsOverlay) CaptureFrame(u *render.UIBuilder, w, h, scale float32, stats render.FrameStats) {
	if d == nil || !d.Enabled || !d.Open || !d.Recording || d.Paused || u == nil {
		return
	}
	if d.tt == nil {
		d.tt = &TimeTravelRecorder{}
	}
	d.tt.Capture(w, h, scale, float32(stats.RenderMs+stats.PresentMs), u.Cmds(), u.TextBuf())
	d.ScrubIdx = d.tt.count - 1
}

// PlaybackFrame returns the selected RecordedFrame when paused on a scrubbed frame.
func (d *DevToolsOverlay) PlaybackFrame() *RecordedFrame {
	if d == nil || !d.Enabled || !d.Open || !d.Paused || d.tt == nil || d.tt.count == 0 {
		return nil
	}
	if d.ScrubIdx < 0 {
		d.ScrubIdx = 0
	}
	if d.ScrubIdx >= d.tt.count {
		d.ScrubIdx = d.tt.count - 1
	}
	return d.tt.FrameAt(d.ScrubIdx)
}

// ExportScrubbedPNG renders the currently scrubbed (or newest captured) frame to a PNG file.
func (d *DevToolsOverlay) ExportScrubbedPNG() (string, error) {
	if d == nil || d.tt == nil || d.tt.count == 0 {
		return "", fmt.Errorf("devtools: no recorded frames to export")
	}
	idx := d.ScrubIdx
	if idx < 0 || idx >= d.tt.count {
		idx = d.tt.count - 1
	}
	rf := d.tt.FrameAt(idx)
	if rf == nil {
		return "", fmt.Errorf("devtools: frame %d unavailable", idx)
	}
	u := render.NewUIBuilder(rf.Scale)
	u.LoadRaw(rf.Scale, rf.Cmds, rf.Text)
	path := fmt.Sprintf("tiven_frame_%d.png", rf.FrameID)
	if err := render.SaveBuilderPNG(u, int(rf.Width), int(rf.Height), path); err != nil {
		return "", err
	}
	d.ExportedPath = path
	d.exportNoticeTTL = 2.5
	return path, nil
}

// ExportScrubbedPNGAsync copies the selected recorded frame and encodes/writes the PNG off the UI thread.
func (d *DevToolsOverlay) ExportScrubbedPNGAsync() string {
	if d == nil || d.tt == nil || d.tt.count == 0 {
		return ""
	}
	idx := d.ScrubIdx
	if idx < 0 || idx >= d.tt.count {
		idx = d.tt.count - 1
	}
	rf := d.tt.FrameAt(idx)
	if rf == nil {
		return ""
	}
	path := fmt.Sprintf("tiven_frame_%d.png", rf.FrameID)
	d.ExportedPath = path
	d.exportNoticeTTL = 2.5
	render.SaveSnapshotPNGAsync(path, int(rf.Width), int(rf.Height), rf.Scale, rf.Cmds, rf.Text, nil)
	return path
}

func (d *DevToolsOverlay) snapshotTrace() ([]remote.TraceFrame, string) {
	if d == nil || d.tt == nil || d.tt.count == 0 {
		return nil, ""
	}
	frames := make([]remote.TraceFrame, 0, d.tt.count)
	var lastID uint64
	for i := range d.tt.count {
		rf := d.tt.FrameAt(i)
		if rf == nil {
			continue
		}
		cmds := make([]render.DrawCmd, len(rf.Cmds))
		copy(cmds, rf.Cmds)
		txt := make([]byte, len(rf.Text))
		copy(txt, rf.Text)
		lastID = rf.FrameID
		frames = append(frames, remote.TraceFrame{
			Frame: remote.Frame{
				FrameID: rf.FrameID,
				Width:   uint32(max(rf.Width, 0)),
				Height:  uint32(max(rf.Height, 0)),
				Scale:   rf.Scale,
				Cmds:    cmds,
				Text:    txt,
			},
			FrameMs: rf.FrameMs,
		})
	}
	if len(frames) == 0 {
		return nil, ""
	}
	return frames, fmt.Sprintf("tiven_trace_%d.tvntrace", lastID)
}

// ExportTrace saves all recorded Time-Travel frames into a .tvntrace file synchronously.
func (d *DevToolsOverlay) ExportTrace() (string, error) {
	frames, path := d.snapshotTrace()
	if len(frames) == 0 {
		return "", fmt.Errorf("devtools: no recorded frames to export")
	}
	if err := remote.SaveTrace(path, frames); err != nil {
		return "", err
	}
	d.ExportedPath = path
	d.exportNoticeTTL = 2.5
	return path, nil
}

// ExportTraceAsync snapshots recorded frames on the UI thread and writes .tvntrace in the background.
func (d *DevToolsOverlay) ExportTraceAsync() string {
	frames, path := d.snapshotTrace()
	if len(frames) == 0 {
		return ""
	}
	d.ExportedPath = path
	d.exportNoticeTTL = 2.5
	go func() {
		_ = remote.SaveTrace(path, frames)
	}()
	return path
}

func (d *DevToolsOverlay) RecordFrame(stats render.FrameStats) {
	if d == nil {
		return
	}
	d.lastStats = stats
	totalMs := float32(stats.RenderMs + stats.PresentMs)
	d.frameMs[d.head] = totalMs
	d.head = (d.head + 1) % len(d.frameMs)
	if d.filled < len(d.frameMs) {
		d.filled++
	}
	if d.exportNoticeTTL > 0 {
		d.exportNoticeTTL -= 0.016
		if d.exportNoticeTTL < 0 {
			d.exportNoticeTTL = 0
		}
	}
	if d.Open {
		d.sampleTick++
		if d.sampleTick%30 == 0 {
			runtime.ReadMemStats(&d.ms)
			if d.prevMalloc > 0 && d.ms.Mallocs >= d.prevMalloc {
				d.lastAllocs = (d.ms.Mallocs - d.prevMalloc) / 30
			}
			d.prevMalloc = d.ms.Mallocs
			d.heapKB = d.ms.Alloc / 1024
		}
	}
}

func (d *DevToolsOverlay) Update(w, h float32, in *core.InputSnapshot) bool {
	if d == nil || !d.Enabled {
		if d != nil && d.Open {
			d.Open = false
			d.scrubDragging = false
		}
		return false
	}
	if in.KeyPressed == core.KeyF12 {
		d.Open = !d.Open
		if !d.Open {
			d.scrubDragging = false
		}
		return true
	}
	if !d.Open {
		return false
	}

	panel := d.panelRect(w, h)
	mx, my := float32(in.MouseX), float32(in.MouseY)
	expanded := d.ttExpanded()

	// Scrub slider drag tracking continues even slightly outside bar.
	if expanded && d.scrubDragging {
		sliderR := core.Rect{X: panel.X + 12, Y: panel.Y + 230, W: panel.W - 24, H: 16}
		if in.MouseDown && d.tt != nil && d.tt.count > 1 {
			t := (mx - sliderR.X) / sliderR.W
			if t < 0 {
				t = 0
			}
			if t > 1 {
				t = 1
			}
			d.ScrubIdx = int(t*float32(d.tt.count-1) + 0.5)
			d.Paused = true
			d.SelectedCmd = -1
			d.CmdScroll = 0
			return true
		}
		d.scrubDragging = false
	}

	if !panel.Contains(mx, my) {
		return false
	}

	// Wheel scrolling inside the DrawCmd list.
	if expanded && in.ScrollY != 0 && d.tt != nil {
		listR := core.Rect{X: panel.X + 12, Y: panel.Y + 252, W: panel.W - 24, H: 104}
		if listR.Contains(mx, my) {
			if rf := d.tt.FrameAt(d.ScrubIdx); rf != nil {
				if in.ScrollY > 0 {
					d.CmdScroll += 2
				} else {
					d.CmdScroll -= 2
				}
				maxScroll := max(len(rf.Cmds)-6, 0)
				if d.CmdScroll < 0 {
					d.CmdScroll = 0
				}
				if d.CmdScroll > maxScroll {
					d.CmdScroll = maxScroll
				}
			}
			return true
		}
	}

	// Scrub slider click initiation.
	if expanded && in.JustPressed() && d.tt != nil && d.tt.count > 0 {
		sliderR := core.Rect{X: panel.X + 12, Y: panel.Y + 230, W: panel.W - 24, H: 16}
		if sliderR.Contains(mx, my) {
			d.scrubDragging = true
			if d.tt.count > 1 {
				t := (mx - sliderR.X) / sliderR.W
				if t < 0 {
					t = 0
				}
				if t > 1 {
					t = 1
				}
				d.ScrubIdx = int(t*float32(d.tt.count-1) + 0.5)
			}
			d.Paused = true
			d.SelectedCmd = -1
			d.CmdScroll = 0
			return true
		}
	}

	if !in.Clicked {
		return false
	}

	closeBtn := core.Rect{X: panel.X + panel.W - 28, Y: panel.Y + 8, W: 20, H: 20}
	if closeBtn.Contains(mx, my) {
		d.Open = false
		return true
	}

	halfW := (panel.W - 30) * 0.5
	dirtyBtn := core.Rect{X: panel.X + 12, Y: panel.Y + panel.H - 32, W: halfW, H: 24}
	flexBtn := core.Rect{X: panel.X + 18 + halfW, Y: panel.Y + panel.H - 32, W: halfW, H: 24}
	if dirtyBtn.Contains(mx, my) {
		d.ShowDirty = !d.ShowDirty
		d.dirtyToggleSeq++
		return true
	}
	if flexBtn.Contains(mx, my) {
		d.ShowFlex = !d.ShowFlex
		return true
	}

	// Time-Travel toolbar row.
	tbY := panel.Y + 174
	recBtn := core.Rect{X: panel.X + 12, Y: tbY, W: 48, H: 22}
	if recBtn.Contains(mx, my) {
		if !d.Recording {
			d.Recording = true
			d.Paused = false
			if d.tt == nil {
				d.tt = &TimeTravelRecorder{}
			}
		} else {
			d.Recording = false
		}
		return true
	}

	pauseBtn := core.Rect{X: panel.X + 64, Y: tbY, W: 48, H: 22}
	if pauseBtn.Contains(mx, my) && d.tt != nil && d.tt.count > 0 {
		d.Paused = !d.Paused
		if !d.Paused {
			d.ScrubIdx = d.tt.count - 1
			d.SelectedCmd = -1
		}
		return true
	}

	prevBtn := core.Rect{X: panel.X + 116, Y: tbY, W: 20, H: 22}
	nextBtn := core.Rect{X: panel.X + 139, Y: tbY, W: 20, H: 22}
	if d.tt != nil && d.tt.count > 0 {
		if prevBtn.Contains(mx, my) {
			d.Paused = true
			if d.ScrubIdx > 0 {
				d.ScrubIdx--
			}
			d.SelectedCmd = -1
			d.CmdScroll = 0
			return true
		}
		if nextBtn.Contains(mx, my) {
			d.Paused = true
			if d.ScrubIdx < d.tt.count-1 {
				d.ScrubIdx++
			}
			d.SelectedCmd = -1
			d.CmdScroll = 0
			return true
		}
	}

	pngBtn := core.Rect{X: panel.X + panel.W - 136, Y: tbY, W: 62, H: 22}
	if pngBtn.Contains(mx, my) && d.tt != nil && d.tt.count > 0 {
		_ = d.ExportScrubbedPNGAsync()
		return true
	}
	traceBtn := core.Rect{X: panel.X + panel.W - 70, Y: tbY, W: 58, H: 22}
	if traceBtn.Contains(mx, my) && d.tt != nil && d.tt.count > 0 {
		_ = d.ExportTraceAsync()
		return true
	}

	// DrawCmd list click selection.
	if expanded && d.tt != nil && d.tt.count > 0 {
		listR := core.Rect{X: panel.X + 12, Y: panel.Y + 252, W: panel.W - 24, H: 104}
		if listR.Contains(mx, my) {
			rf := d.tt.FrameAt(d.ScrubIdx)
			if rf != nil {
				row := int((my - listR.Y - 2) / 16)
				idx := d.CmdScroll + row
				if idx >= 0 && idx < len(rf.Cmds) {
					if d.SelectedCmd == idx {
						d.SelectedCmd = -1
					} else {
						d.SelectedCmd = idx
					}
				}
			}
			return true
		}
	}
	return true
}

func (d *DevToolsOverlay) Draw(u *render.UIBuilder, th *core.ThemePalette, w, h float32, backendName string, scale float32, insp *core.LayoutInspector, in *core.InputSnapshot) {
	if d == nil || !d.Enabled || !d.Open {
		return
	}

	th = core.ResolveTheme(th)
	loc := i18n.Resolve(d.I18n)

	// Dirty-rect tile heatmap overlay
	if d.ShowDirty && d.lastStats.DirtyW > 0 && d.lastStats.DirtyH > 0 {
		inv := float32(1.0)
		if scale > 0.1 {
			inv = 1.0 / scale
		}
		dx := float32(d.lastStats.DirtyX) * inv
		dy := float32(d.lastStats.DirtyY) * inv
		dw := float32(d.lastStats.DirtyW) * inv
		dh := float32(d.lastStats.DirtyH) * inv
		u.Rect(dx, dy, dw, dh, core.WithAlpha(th.Warning, 24), core.WithAlpha(th.Danger, 24), core.WithAlpha(th.Warning, 204), 4, 1.5)
	}

	// Flex layout inspector wireframe
	if d.ShowFlex && insp != nil {
		DrawInspectorOverlay(u, th, insp, w, h, in, &d.sb)
	}

	// 2b. Time-Travel selected DrawCmd bounding-box highlight over UI
	if d.SelectedCmd >= 0 && d.tt != nil && d.tt.count > 0 {
		if rf := d.tt.FrameAt(d.ScrubIdx); rf != nil && d.SelectedCmd < len(rf.Cmds) {
			cmd := rf.Cmds[d.SelectedCmd]
			inv := float32(1.0)
			if rf.Scale > 0.1 {
				inv = 1.0 / rf.Scale
			}
			bx := cmd.X * inv
			by := cmd.Y * inv
			bw := cmd.W * inv
			bh := cmd.H * inv
			if cmd.Kind == render.CmdLine {
				x0, y0, x1, y1 := bx, by, bw, bh
				if x1 < x0 {
					x0, x1 = x1, x0
				}
				if y1 < y0 {
					y0, y1 = y1, y0
				}
				bx, by, bw, bh = x0-2, y0-2, (x1-x0)+4, (y1-y0)+4
			}
			if bw < 2 {
				bw = 2
			}
			if bh < 2 {
				bh = 2
			}
			u.Rect(bx, by, bw, bh, core.WithAlpha(th.Accent, 40), core.WithAlpha(th.Accent, 40), th.Accent, 2, 2.0)
		}
	}

	// Floating DevTools HUD card (bottom-right)
	panel := d.panelRect(w, h)
	px, py, pw, ph := panel.X, panel.Y, panel.W, panel.H
	expanded := d.ttExpanded()

	u.Shadow(px, py+4, pw, ph, 10, 16, th.ShadowColor)
	u.Glass(px, py, pw, ph, th.GlassTint, th.GlassSheen, th.GlassBorder, 10, 1.0)

	// Header
	u.Text(px+12, py+10, core.FontBold, 12, th.Accent, dtLabel(loc, "devtools.title", "DevTools"))
	u.Text(px+122, py+11, core.FontMono, 10, th.TextMuted, backendName)
	closeBtn := core.Rect{X: px + pw - 28, Y: py + 8, W: 20, H: 20}
	u.Rect(closeBtn.X, closeBtn.Y, closeBtn.W, closeBtn.H, th.SecBg1, th.SecBg1, th.Border, 6, 1)
	u.TextCentered(closeBtn.X, closeBtn.Y, closeBtn.W, closeBtn.H, core.FontBold, 10, th.TextSecondary, "×")

	// Compute sparkline stats
	var minMs, maxMs, sumMs float32
	if d.filled > 0 {
		minMs = 9999
		for i := 0; i < d.filled; i++ {
			v := d.frameMs[i]
			if v < minMs {
				minMs = v
			}
			if v > maxMs {
				maxMs = v
			}
			sumMs += v
		}
		sumMs /= float32(d.filled)
	}
	fps := float32(0)
	if sumMs > 0.01 {
		fps = 1000.0 / sumMs
	}

	// Metrics line 1: avg/max ms + FPS
	line1 := d.sb.Reset().
		Str("Avg ").Float32(sumMs, 2).Str("ms  Max ").Float32(maxMs, 2).
		Str("ms  (").Int(int(fps)).Str(" FPS)").StringUnsafe()
	u.Text(px+12, py+34, core.FontMono, 11, th.TextPrimary, line1)

	// Metrics line 2: Dirty tiles + Allocs + Heap
	line2 := d.sb.Reset().
		Str("Dirty: ").Int(d.lastStats.DirtyTiles).Byte('/').Int(d.lastStats.TotalTiles).
		Str("  Allocs/f: ").Int(int(d.lastAllocs)).
		Str("  Heap: ").Int(int(d.heapKB)).Str("KB").StringUnsafe()
	allocCol := th.Success
	if d.lastAllocs > 0 {
		allocCol = th.Warning
	}
	u.Text(px+12, py+51, core.FontMono, 10, allocCol, line2)

	// 120-frame Sparkline graph box
	gx, gy, gw, gh := px+12, py+70, pw-24, float32(96)
	u.Rect(gx, gy, gw, gh, th.Sunken, th.Sunken, th.Border, 6, 1)

	scaleMax := maxMs * 1.15
	if scaleMax < 20.0 {
		scaleMax = 20.0
	}
	plotTop := gy + 4
	plotBot := gy + gh - 4
	plotH := plotBot - plotTop
	plotY := func(ms float32) float32 {
		if ms < 0 {
			ms = 0
		}
		if ms > scaleMax {
			ms = scaleMax
		}
		y := plotBot - (ms/scaleMax)*plotH
		if y < plotTop {
			return plotTop
		}
		if y > plotBot {
			return plotBot
		}
		return y
	}

	u.PushClip(gx+2, gy+2, gw-4, gh-4)
	y60 := plotY(16.6)
	if y60 > plotTop && y60 < plotBot {
		u.Line(gx+2, y60, gx+gw-2, y60, 1, core.WithAlpha(th.Warning, 96))
	}
	n := d.filled
	if n > 1 {
		stepX := (gw - 8) / float32(len(d.frameMs)-1)
		startIdx := (d.head - n + len(d.frameMs)) % len(d.frameMs)
		prevX := gx + 4
		prevY := plotY(d.frameMs[startIdx])
		for i := 1; i < n; i++ {
			idx := (startIdx + i) % len(d.frameMs)
			v := d.frameMs[idx]
			cx := gx + 4 + float32(i)*stepX
			cy := plotY(v)
			col := th.Info
			if v > 16.6 {
				col = th.Danger
			} else if v > 8.3 {
				col = th.Warning
			}
			u.Line(prevX, prevY, cx, cy, 1.5, col)
			prevX, prevY = cx, cy
		}
	}
	u.PopClip()

	// Time-Travel toolbar
	tbY := py + 174
	recBg, recFg := th.SecBg1, th.TextSecondary
	if d.Recording {
		recBg, recFg = th.Danger, th.OnDanger
	}
	u.Rect(px+12, tbY, 48, 22, recBg, recBg, th.Border, 5, 1)
	u.TextCentered(px+12, tbY, 48, 22, core.FontBold, 10, recFg, dtLabel(loc, "devtools.record", "Rec"))

	pLbl := dtLabel(loc, "devtools.pause", "Pause")
	pBg, pFg := th.SecBg1, th.TextSecondary
	if d.Paused {
		pLbl = dtLabel(loc, "devtools.live", "Live")
		pBg, pFg = th.AccentFill, th.AccentText
	}
	u.Rect(px+64, tbY, 48, 22, pBg, pBg, th.Border, 5, 1)
	u.TextCentered(px+64, tbY, 48, 22, core.FontBold, 10, pFg, pLbl)

	u.Rect(px+116, tbY, 20, 22, th.SecBg1, th.SecBg1, th.Border, 5, 1)
	u.TextCentered(px+116, tbY, 20, 22, core.FontBold, 10, th.TextPrimary, "<")
	u.Rect(px+139, tbY, 20, 22, th.SecBg1, th.SecBg1, th.Border, 5, 1)
	u.TextCentered(px+139, tbY, 20, 22, core.FontBold, 10, th.TextPrimary, ">")

	u.Rect(px+pw-136, tbY, 62, 22, th.SecBg1, th.SecBg1, th.Border, 5, 1)
	u.TextCentered(px+pw-136, tbY, 62, 22, core.FontBold, 10, th.TextPrimary, "PNG")
	u.Rect(px+pw-70, tbY, 58, 22, th.SecBg1, th.SecBg1, th.Border, 5, 1)
	u.TextCentered(px+pw-70, tbY, 58, 22, core.FontBold, 10, th.TextPrimary, dtLabel(loc, "devtools.export_trace", "Trace"))

	// Expanded Time-Travel scrubber + DrawCmd list
	if expanded && d.tt != nil && d.tt.count > 0 {
		rf := d.tt.FrameAt(d.ScrubIdx)
		var fid uint64
		var cmdN int
		if rf != nil {
			fid = rf.FrameID
			cmdN = len(rf.Cmds)
		}
		if d.ScrubIdx > 0 && rf != nil {
			if !d.diffCacheValid || d.diffCacheScrub != d.ScrubIdx || d.diffCacheNextID != d.tt.nextID {
				prev := d.tt.FrameAt(d.ScrubIdx - 1)
				if prev != nil {
					d.diffAdded, d.diffModified, d.diffRemoved = remote.DiffCmdCounts(prev.Cmds, rf.Cmds)
				} else {
					d.diffAdded, d.diffModified, d.diffRemoved = 0, 0, 0
				}
				d.diffCacheValid = true
				d.diffCacheScrub = d.ScrubIdx
				d.diffCacheNextID = d.tt.nextID
			}
		} else {
			d.diffCacheValid = false
			d.diffAdded, d.diffModified, d.diffRemoved = 0, 0, 0
		}
		metaBuf := d.sb.Reset().
			Str("F#").Int(int(fid)).Str(" (").Int(d.ScrubIdx + 1).Byte('/').Int(d.tt.count).
			Str(") ").Str(dtLabel(loc, "devtools.cmds_header", "Cmds")).Str(": ").Int(cmdN)
		if d.diffCacheValid {
			metaBuf.Str("  +").Int(d.diffAdded).Str(" ~").Int(d.diffModified).Str(" -").Int(d.diffRemoved)
		}
		u.Text(px+12, py+206, core.FontMono, 10, th.TextSecondary, metaBuf.StringUnsafe())

		if d.exportNoticeTTL > 0 && d.ExportedPath != "" {
			saved := d.sb.Reset().Str(dtLabel(loc, "devtools.exported", "Saved")).Str(": ").Str(d.ExportedPath).StringUnsafe()
			u.Text(px+12, py+218, core.FontMono, 9, th.Success, saved)
		}

		// Scrub track
		slX, slY, slW := px+12, py+235, pw-24
		u.Rect(slX, slY, slW, 6, th.TrackBg, th.TrackBg, th.TrackBorder, 3, 1)
		ratio := float32(1)
		if d.tt.count > 1 {
			ratio = float32(d.ScrubIdx) / float32(d.tt.count-1)
		}
		fillW := slW * ratio
		if fillW > 2 {
			u.Rect(slX, slY, fillW, 6, th.AccentFill, th.AccentFill, 0, 3, 0)
		}
		kx := slX + fillW - 6
		u.Rect(kx, slY-3, 12, 12, th.KnobBg, th.KnobBg, th.Accent, 6, 1.5)

		// DrawCmd list box
		listR := core.Rect{X: px + 12, Y: py + 252, W: pw - 24, H: 104}
		u.Rect(listR.X, listR.Y, listR.W, listR.H, th.Sunken, th.Sunken, th.Border, 6, 1)
		u.PushClip(listR.X+2, listR.Y+2, listR.W-4, listR.H-4)
		if rf != nil {
			const rowH = float32(16)
			for row := range 6 {
				ci := d.CmdScroll + row
				if ci >= len(rf.Cmds) {
					break
				}
				c := rf.Cmds[ci]
				ry := listR.Y + 4 + float32(row)*rowH
				if ci == d.SelectedCmd {
					u.Rect(listR.X+2, ry, listR.W-4, rowH, th.SelectionBg, th.SelectionBg, th.Accent, 3, 1)
				}
				lbl := d.sb.Reset().
					Byte('#').Int(ci).Byte(' ').Str(c.Kind.String()).
					Str(" (").Int(int(c.X)).Byte(',').Int(int(c.Y)).Byte(' ').
					Int(int(c.W)).Byte('x').Int(int(c.H)).Byte(')').StringUnsafe()
				fg := th.TextSecondary
				if ci == d.SelectedCmd {
					fg = th.TextPrimary
				}
				u.Text(listR.X+6, ry+2, core.FontMono, 9, fg, lbl)
			}
		}
		u.PopClip()
	}

	// Bottom toggles: Dirty Heatmap & Flex Inspector
	halfW := (pw - 30) * 0.5
	dirtyBtn := core.Rect{X: px + 12, Y: py + ph - 32, W: halfW, H: 24}
	flexBtn := core.Rect{X: px + 18 + halfW, Y: py + ph - 32, W: halfW, H: 24}
	dBg, dFg := th.SecBg1, th.TextSecondary
	if d.ShowDirty {
		dBg, dFg = th.Warning, th.OnStatus
	}
	u.Rect(dirtyBtn.X, dirtyBtn.Y, dirtyBtn.W, dirtyBtn.H, dBg, dBg, th.Border, 6, 1)
	u.TextCentered(dirtyBtn.X, dirtyBtn.Y, dirtyBtn.W, dirtyBtn.H, core.FontBold, 10, dFg, dtLabel(loc, "devtools.dirty_heatmap", "Heatmap"))

	fBg, fFg := th.SecBg1, th.TextSecondary
	if d.ShowFlex {
		fBg, fFg = th.AccentFill, th.AccentText
	}
	u.Rect(flexBtn.X, flexBtn.Y, flexBtn.W, flexBtn.H, fBg, fBg, th.Border, 6, 1)
	u.TextCentered(flexBtn.X, flexBtn.Y, flexBtn.W, flexBtn.H, core.FontBold, 10, fFg, dtLabel(loc, "devtools.flex_inspector", "Flex"))
}
