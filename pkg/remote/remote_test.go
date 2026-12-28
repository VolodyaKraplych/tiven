package remote

import (
	"encoding/binary"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/VolodyaKraplych/tiven/pkg/core"
	"github.com/VolodyaKraplych/tiven/pkg/render"
)

func sampleFrame() Frame {
	txt := []byte("Привіт, tiven!")
	cmds := []render.DrawCmd{
		{Kind: render.CmdRect, X: 0, Y: 0, W: 640, H: 480, Color: 0xFF111214},
		{Kind: render.CmdRect, X: 16, Y: 16, W: 200, H: 36, Color: 0xFFE59A38, Radius: 6},
		{Kind: render.CmdText, X: 28, Y: 24, W: 14, H: 1, Color: 0xFF111214, Color2: 0, BorderColor: uint32(len(txt))},
		{Kind: render.CmdGlass, X: 40, Y: 80, W: 300, H: 120, Color: 0xCC181A1D, Color2: 0x1AFFFFFF, BorderColor: 0xFF3A3F47, Radius: 10, BorderW: 1},
		{Kind: render.CmdLine, X: 10, Y: 10, W: 120, H: 40, Color: 0xFFE59A38, BorderW: 2},
	}
	return Frame{
		FrameID: 42,
		Width:   640,
		Height:  480,
		Scale:   1.25,
		Cmds:    cmds,
		Text:    txt,
	}
}

func TestFrameAndInputRoundTrip(t *testing.T) {
	var enc Encoder
	var dec Decoder

	src := sampleFrame()
	pkt, err := enc.EncodeFrame(src)
	if err != nil {
		t.Fatalf("EncodeFrame: %v", err)
	}
	got, err := dec.DecodeFrame(pkt)
	if err != nil {
		t.Fatalf("DecodeFrame: %v", err)
	}
	if got.FrameID != src.FrameID || got.Width != src.Width || got.Height != src.Height || got.Scale != src.Scale {
		t.Fatalf("header mismatch: got %+v, want %+v", got, src)
	}
	if len(got.Cmds) != len(src.Cmds) {
		t.Fatalf("cmd count got %d, want %d", len(got.Cmds), len(src.Cmds))
	}
	for i := range src.Cmds {
		if got.Cmds[i] != src.Cmds[i] {
			t.Fatalf("cmd[%d] mismatch: got %+v, want %+v", i, got.Cmds[i], src.Cmds[i])
		}
	}
	if string(got.Text) != string(src.Text) {
		t.Fatalf("text got %q, want %q", string(got.Text), string(src.Text))
	}

	ev := InputEvent{
		MouseX: 120, MouseY: 85, ScrollY: -24,
		KeyPressed: int32(core.KeyEnter), Mods: int32(core.ModCtrl),
		Width: 640, Height: 480, Scale: 1.5,
		MouseDown: true, Clicked: true, RightClicked: false, Resized: true,
		TextUTF8: "Їжак",
	}
	ipkt := enc.EncodeInput(ev)
	gotEv, err := dec.DecodeInput(ipkt)
	if err != nil {
		t.Fatalf("DecodeInput: %v", err)
	}
	if gotEv != ev {
		t.Fatalf("input mismatch: got %+v, want %+v", gotEv, ev)
	}
}

func TestDecodeFrameRejectsInvalidTextBounds(t *testing.T) {
	var enc Encoder
	var dec Decoder

	badCases := []struct {
		name string
		off  uint32
		ln   uint32
	}{
		{"offset_past_end", 10, 1},
		{"length_past_end", 2, 10},
		{"uint32_overflow", 0xFFFFFFF8, 16},
	}

	for _, tc := range badCases {
		f := Frame{
			FrameID: 1, Width: 100, Height: 100, Scale: 1.0,
			Cmds: []render.DrawCmd{
				{Kind: render.CmdText, Color2: tc.off, BorderColor: tc.ln},
			},
			Text: []byte("abc"),
		}
		pkt, err := enc.EncodeFrame(f)
		if err != nil {
			t.Fatalf("%s encode: %v", tc.name, err)
		}
		// Ensure bad packet is rejected regardless of RLE.
		if _, err := dec.DecodeFrame(pkt); !errors.Is(err, ErrTextBounds) {
			t.Fatalf("%s: expected ErrTextBounds, got %v", tc.name, err)
		}
	}

	// Corrupt envelope magic check.
	pkt := make([]byte, envelopeSize+frameHeaderSize)
	binary.LittleEndian.PutUint32(pkt[0:4], 0xDEADBEEF)
	if _, err := dec.DecodeFrame(pkt); !errors.Is(err, ErrBadMagic) {
		t.Fatalf("expected ErrBadMagic, got %v", err)
	}
}

func TestLoopbackTCPMirrorAndIdleReconnect(t *testing.T) {
	srv, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer srv.Close()

	f := sampleFrame()
	if !srv.Publish(int(f.Width), int(f.Height), f.Scale, f.Cmds, f.Text) {
		t.Fatal("expected initial Publish to return true")
	}
	// Identical frame must be skipped by hash.
	if srv.Publish(int(f.Width), int(f.Height), f.Scale, f.Cmds, f.Text) {
		t.Fatal("expected identical Publish to be skipped")
	}

	// Connect client AFTER host published and went idle.
	cli, err := Dial(srv.Addr())
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer cli.Close()

	u := render.NewUIBuilder(1.0)
	var gotOK bool
	var info FrameInfo
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if info, gotOK = cli.TakeLatest(u); gotOK {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !gotOK {
		t.Fatal("newly connected client did not immediately receive cached frame while host was idle")
	}
	if info.FrameID != 1 || info.Width != 640 || info.Height != 480 || info.Scale != 1.25 || u.CmdCount() != len(f.Cmds) {
		t.Fatalf("unexpected received frame: %+v cmds=%d", info, u.CmdCount())
	}

	// Round-trip input from client to host.
	wantEv := InputEvent{MouseX: 77, MouseY: 44, Clicked: true, KeyPressed: 'K', TextUTF8: "Привіт"}
	if err := cli.SendInput(wantEv); err != nil {
		t.Fatalf("SendInput: %v", err)
	}
	var in core.InputSnapshot
	gotIn := false
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if srv.DrainInput(&in) {
			gotIn = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !gotIn {
		t.Fatal("server did not receive client input event")
	}
	if in.MouseX != 77 || in.MouseY != 44 || !in.Clicked || in.KeyPressed != 'K' || in.TextUTF8 != "Привіт" {
		t.Fatalf("unexpected drained input: %+v", in)
	}
}

func TestAutoReconnectAcrossServerRestart(t *testing.T) {
	srv1, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen 1: %v", err)
	}
	addr := srv1.Addr()
	f := sampleFrame()
	srv1.Publish(int(f.Width), int(f.Height), f.Scale, f.Cmds, f.Text)

	cli := DialAutoReconnect(addr, 50*time.Millisecond)
	defer cli.Close()

	u := render.NewUIBuilder(1.0)
	waitFrame := func(wantCmds int) bool {
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if _, ok := cli.TakeLatest(u); ok && u.CmdCount() == wantCmds {
				return true
			}
			time.Sleep(15 * time.Millisecond)
		}
		return false
	}
	if !waitFrame(len(f.Cmds)) {
		srv1.Close()
		t.Fatal("auto-reconnect client did not receive initial frame")
	}

	// Simulate hot-reload restart on same address with a new frame.
	srv1.Close()
	time.Sleep(60 * time.Millisecond)

	srv2, err := Listen(addr)
	if err != nil {
		t.Fatalf("Listen 2 on %s: %v", addr, err)
	}
	defer srv2.Close()
	f2 := sampleFrame()
	f2.Cmds = append(f2.Cmds, render.DrawCmd{Kind: render.CmdRect, X: 8, Y: 8, W: 24, H: 24, Color: 0xFFE59A38})
	srv2.Publish(int(f2.Width), int(f2.Height), f2.Scale, f2.Cmds, f2.Text)

	if !waitFrame(len(f2.Cmds)) {
		t.Fatal("auto-reconnect client did not receive frame after server restart")
	}
}

var benchHashSink uint64
var benchPktLen int

func BenchmarkHashFrame(b *testing.B) {
	f := sampleFrame()
	b.ReportAllocs()
	for b.Loop() {
		benchHashSink = HashFrame(f.Cmds, f.Text)
	}
}

func BenchmarkEncodeFrame(b *testing.B) {
	var enc Encoder
	f := sampleFrame()
	// Warm up reusable buffers before timing.
	if _, err := enc.EncodeFrame(f); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		pkt, err := enc.EncodeFrame(f)
		if err != nil {
			b.Fatal(err)
		}
		benchPktLen = len(pkt)
	}
}

func TestFitTransformAndInverseTouch(t *testing.T) {
	// Stream 1040x650 @ 1.0x into a portrait phone viewport 720x1500 starting at safe-area y=63.
	vt := ComputeFitTransform(FrameInfo{Width: 1040, Height: 650, Scale: 1.0}, core.Rect{X: 0, Y: 63, W: 720, H: 1500})
	if vt.DstW < 719.5 || vt.DstW > 720.0 || vt.DstH > 1500.0 {
		t.Fatalf("expected DstW ~= 720 (<= 720) and DstH <= 1500, got %.2fx%.2f", vt.DstW, vt.DstH)
	}
	if vt.OffX != 0 || math.Signbit(float64(vt.OffX)) {
		t.Fatalf("expected OffX == +0.00 when width-limited, got %.2f (signbit=%v)", vt.OffX, math.Signbit(float64(vt.OffX)))
	}
	if vt.OffY < 63 {
		t.Fatalf("expected OffY >= safe-area top 63, got %.2f", vt.OffY)
	}

	vtH := ComputeFitTransform(FrameInfo{Width: 650, Height: 1040, Scale: 1.0}, core.Rect{X: 0, Y: 0, W: 1500, H: 720})
	if vtH.DstH < 719.5 || vtH.DstH > 720.0 || vtH.DstW > 1500.0 {
		t.Fatalf("expected height-limited DstH ~= 720 (<= 720), got %.2fx%.2f", vtH.DstW, vtH.DstH)
	}
	if vtH.OffY != 0 || math.Signbit(float64(vtH.OffY)) {
		t.Fatalf("expected OffY == +0.00 when height-limited, got %.2f (signbit=%v)", vtH.OffY, math.Signbit(float64(vtH.OffY)))
	}

	src := []render.DrawCmd{
		{Kind: render.CmdRect, X: 100, Y: 50, W: 200, H: 40, Radius: 8, BorderW: 1},
		{Kind: render.CmdText, X: 110, Y: 60, W: 14, H: 1 /* fontID=Bold */},
		{Kind: render.CmdLine, X: 0, Y: 0, W: 1040, H: 650, Radius: 2},
		{Kind: render.CmdClipPop},
	}
	var dst []render.DrawCmd
	vt.TransformCmds(&dst, src, 720, 1604, 0xFF111214)
	if len(dst) != len(src)+3 {
		t.Fatalf("expected %d cmds, got %d", len(src)+3, len(dst))
	}
	if dst[3].Kind != render.CmdText || dst[3].H != 1 {
		t.Fatalf("expected CmdText fontID preserved as 1, got %v", dst[3].H)
	}

	// Verify round-trip touch mapping from center of transformed rect back to host logical center.
	rectCenterX := dst[2].X + dst[2].W*0.5
	rectCenterY := dst[2].Y + dst[2].H*0.5
	hx, hy, inside := vt.InverseTouch(rectCenterX, rectCenterY)
	if !inside {
		t.Fatal("expected mapped touch inside fit viewport")
	}
	if hx < 199 || hx > 201 || hy < 69 || hy > 71 {
		t.Fatalf("expected host center (200,70), got (%d,%d)", hx, hy)
	}
	if _, _, ok := vt.InverseTouch(10, 10); ok {
		t.Fatal("expected touch in safe-area margin to be outside fit viewport")
	}

	allocs := testing.AllocsPerRun(100, func() {
		vt.TransformCmds(&dst, src, 720, 1604, 0xFF111214)
	})
	if allocs != 0 {
		t.Fatalf("TransformCmds allocated %.2f times/run, expected 0", allocs)
	}
}

func TestSendSnapshotMouseUpWithoutMotionAndResized(t *testing.T) {
	srv, err := Listen("127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer srv.Close()

	cli, err := Dial(srv.Addr())
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer cli.Close()

	drainWait := func(dst *core.InputSnapshot) bool {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if srv.DrainInput(dst) {
				return true
			}
			time.Sleep(2 * time.Millisecond)
		}
		return false
	}

	// Initial press at (50, 60).
	snap := &core.InputSnapshot{MouseX: 50, MouseY: 60, MouseDown: true, Width: 800, Height: 600, Scale: 1}
	if err := cli.SendSnapshot(snap); err != nil {
		t.Fatalf("SendSnapshot press: %v", err)
	}
	var got core.InputSnapshot
	if !drainWait(&got) || !got.MouseDown || got.MouseX != 50 || got.MouseY != 60 {
		t.Fatalf("expected press at (50,60), got %+v", got)
	}

	// Stationary duplicate frame must be skipped.
	if err := cli.SendSnapshot(snap); err != nil {
		t.Fatalf("SendSnapshot idle: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	var idle core.InputSnapshot
	if srv.DrainInput(&idle) {
		t.Fatalf("unexpected duplicate input drained: %+v", idle)
	}

	// MouseUp at identical (50, 60) with no pointer motion must still be sent.
	snap.MouseDown = false
	if err := cli.SendSnapshot(snap); err != nil {
		t.Fatalf("SendSnapshot release: %v", err)
	}
	got = core.InputSnapshot{}
	if !drainWait(&got) || got.MouseDown || got.MouseX != 50 || got.MouseY != 60 {
		t.Fatalf("expected release without motion at (50,60), got %+v", got)
	}

	// Stationary Resized event must be forwarded.
	snap.Resized = true
	if err := cli.SendSnapshot(snap); err != nil {
		t.Fatalf("SendSnapshot resize: %v", err)
	}
	got = core.InputSnapshot{}
	if !drainWait(&got) || !got.Resized {
		t.Fatalf("expected Resized=true, got %+v", got)
	}
}
