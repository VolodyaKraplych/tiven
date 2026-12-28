package remote

import (
	"path/filepath"
	"testing"

	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func TestTraceSaveLoadRoundTripAndDiff(t *testing.T) {
	f1 := sampleFrame()
	f2 := sampleFrame()
	f2.FrameID = 43
	f2.Cmds = append([]render.DrawCmd(nil), f1.Cmds...)
	f2.Cmds[1].X = 48
	f2.Cmds = append(f2.Cmds, render.DrawCmd{Kind: render.CmdRect, X: 20, Y: 20, W: 10, H: 10, Color: 0xFFE59A38})
	f2.Text = append([]byte(nil), f1.Text...)

	path := filepath.Join(t.TempDir(), "sample.tvntrace")
	in := []TraceFrame{
		{Frame: f1, FrameMs: 0.75},
		{Frame: f2, FrameMs: 1.25},
	}
	if err := SaveTrace(path, in); err != nil {
		t.Fatalf("SaveTrace: %v", err)
	}

	got, err := LoadTrace(path)
	if err != nil {
		t.Fatalf("LoadTrace: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("loaded %d frames, want 2", len(got))
	}
	if got[0].Frame.FrameID != 42 || got[0].FrameMs != 0.75 || string(got[0].Frame.Text) != string(f1.Text) {
		t.Fatalf("frame[0] mismatch: %+v", got[0])
	}
	if got[1].Frame.FrameID != 43 || got[1].FrameMs != 1.25 || len(got[1].Frame.Cmds) != len(f2.Cmds) {
		t.Fatalf("frame[1] mismatch: %+v", got[1])
	}

	diff := DiffFrames(got[0].Frame, got[1].Frame)
	if diff.Added != 1 || diff.Modified != 1 || diff.Removed != 0 || diff.TextDelta != 0 {
		t.Fatalf("unexpected DiffFrames: %+v", diff)
	}
	add, mod, rem := DiffCmdCounts(got[0].Frame.Cmds, got[1].Frame.Cmds)
	if add != 1 || mod != 1 || rem != 0 {
		t.Fatalf("unexpected DiffCmdCounts: +%d ~%d -%d", add, mod, rem)
	}
}
