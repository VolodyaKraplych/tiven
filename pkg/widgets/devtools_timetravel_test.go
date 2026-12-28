//go:build cgo

package widgets

import (
	"os"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestDevToolsTimeTravelRingAndExport(t *testing.T) {
	render.FontInit()
	defer render.FontShutdown()

	dev := NewDevToolsOverlay()
	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	u.Rect(0, 0, 320, 200, core.ResolveTheme(nil).BgTop, core.ResolveTheme(nil).BgBot, 0, 0, 0)
	u.Rect(16, 16, 120, 40, core.ResolveTheme(nil).AccentFill, core.ResolveTheme(nil).AccentFill, 0, 6, 0)

	// Closed DevTools must never allocate or record.
	allocsClosed := testing.AllocsPerRun(20, func() {
		dev.CaptureFrame(u, 320, 200, 1.0, render.FrameStats{})
	})
	if allocsClosed != 0 {
		t.Fatalf("closed CaptureFrame allocs = %v, want 0", allocsClosed)
	}
	if dev.tt != nil {
		t.Fatal("expected lazy TimeTravelRecorder to remain nil when closed")
	}

	// Open and enable recording: wrap past 120 frames.
	dev.Open = true
	dev.Recording = true
	for i := range TimeTravelFrames + 15 {
		u.Reset(1.0)
		u.Rect(0, 0, 320, 200, core.ResolveTheme(nil).BgTop, core.ResolveTheme(nil).BgBot, 0, 0, 0)
		u.Rect(float32(i%100), 16, 80, 36, core.ResolveTheme(nil).AccentFill, core.ResolveTheme(nil).AccentFill, 0, 6, 0)
		dev.CaptureFrame(u, 320, 200, 1.0, render.FrameStats{RenderMs: 0.5})
	}
	if dev.tt.Len() != TimeTravelFrames {
		t.Fatalf("ring count = %d, want %d", dev.tt.Len(), TimeTravelFrames)
	}
	oldest := dev.tt.FrameAt(0)
	newest := dev.tt.FrameAt(dev.tt.Len() - 1)
	if oldest == nil || newest == nil || oldest.FrameID != 16 || newest.FrameID != 135 {
		t.Fatalf("wrap mismatch: oldest=%+v newest=%+v", oldest, newest)
	}

	// Steady-state CaptureFrame after warmup must be strictly 0 allocs.
	allocsRec := testing.AllocsPerRun(20, func() {
		dev.CaptureFrame(u, 320, 200, 1.0, render.FrameStats{RenderMs: 0.5})
	})
	if allocsRec != 0 {
		t.Fatalf("warmed CaptureFrame allocs = %v, want 0", allocsRec)
	}

	// Pause + scrub returns chosen frame.
	dev.Paused = true
	dev.ScrubIdx = 0
	pf := dev.PlaybackFrame()
	if pf == nil || pf.FrameID != dev.tt.FrameAt(0).FrameID {
		t.Fatalf("PlaybackFrame mismatch: got %+v", pf)
	}

	// Export scrubbed frame to PNG and verify file header.
	path, err := dev.ExportScrubbedPNG()
	if err != nil {
		t.Fatalf("ExportScrubbedPNG: %v", err)
	}
	defer os.Remove(path)
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) < 16 || string(raw[1:4]) != "PNG" {
		t.Fatalf("exported PNG invalid: err=%v len=%d", err, len(raw))
	}

	// Export full ring buffer to .tvntrace and verify cached diff stays 0 allocs in Draw.
	tracePath, err := dev.ExportTrace()
	if err != nil {
		t.Fatalf("ExportTrace: %v", err)
	}
	defer os.Remove(tracePath)
	tRaw, err := os.ReadFile(tracePath)
	if err != nil || len(tRaw) < 8 || string(tRaw[0:4]) != "TVNT" {
		t.Fatalf("exported trace invalid: err=%v len=%d", err, len(tRaw))
	}

	dev.ScrubIdx = 5
	u.Reset(1.0)
	var in core.InputSnapshot
	dev.Draw(u, core.ResolveTheme(nil), 800, 600, "headless", 1.0, nil, &in)
	if !dev.diffCacheValid {
		t.Fatal("expected diffCacheValid=true after Draw on scrubbed frame > 0")
	}
	allocsDraw := testing.AllocsPerRun(100, func() {
		u.Reset(1.0)
		dev.Draw(u, core.ResolveTheme(nil), 800, 600, "headless", 1.0, nil, &in)
	})
	if allocsDraw != 0 {
		t.Fatalf("DevTools.Draw with cached diff allocated %.2f times/run, expected 0", allocsDraw)
	}
}

func TestDevToolsSparklineClamp(t *testing.T) {
	dev := NewDevToolsOverlay()
	dev.Open = true
	dev.ShowDirty = false
	dev.ShowFlex = false

	samples := []float64{-5.0, 0.0, 8.0, 16.6, 150.0, 999.0, 12.0}
	for _, ms := range samples {
		dev.RecordFrame(render.FrameStats{RenderMs: ms})
	}

	u := render.NewUIBuilder(1.0)
	u.Reset(1.0)
	var in core.InputSnapshot
	dev.Draw(u, core.ResolveTheme(nil), 800, 600, "wayland-vk", 1.0, nil, &in)

	panel := dev.panelRect(800, 600)
	gy, gh := panel.Y+70, float32(96)
	plotTop := gy + 4
	plotBot := gy + gh - 4

	cmds := u.Cmds()
	clipDepth := 0
	lineCount := 0
	for _, c := range cmds {
		switch c.Kind {
		case render.CmdClipPush:
			clipDepth++
		case render.CmdClipPop:
			clipDepth--
		case render.CmdLine:
			lineCount++
			if clipDepth <= 0 {
				t.Fatalf("sparkline line drawn outside PushClip/PopClip: %+v", c)
			}
			if c.Y < plotTop-0.01 || c.Y > plotBot+0.01 || c.H < plotTop-0.01 || c.H > plotBot+0.01 {
				t.Fatalf("sparkline line Y out of bounds [%v, %v]: y0=%v y1=%v", plotTop, plotBot, c.Y, c.H)
			}
		}
	}
	if lineCount < len(samples)-1 {
		t.Fatalf("expected at least %d sparkline lines, got %d", len(samples)-1, lineCount)
	}
	if clipDepth != 0 {
		t.Fatalf("unbalanced clip stack after DevTools.Draw: depth=%d", clipDepth)
	}
}
