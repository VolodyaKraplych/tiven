//go:build cgo

package render

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func makeSolidRGBA(w, h int, r, g, b, a byte) []byte {
	buf := make([]byte, w*h*4)
	for i := 0; i < w*h; i++ {
		buf[i*4+0] = r
		buf[i*4+1] = g
		buf[i*4+2] = b
		buf[i*4+3] = a
	}
	return buf
}

func TestMultiImageRender(t *testing.T) {
	const texSz = 16
	tRed := TextureCreate(texSz, texSz, makeSolidRGBA(texSz, texSz, 255, 0, 0, 255))
	tGreen := TextureCreate(texSz, texSz, makeSolidRGBA(texSz, texSz, 0, 255, 0, 255))
	tBlue := TextureCreate(texSz, texSz, makeSolidRGBA(texSz, texSz, 0, 0, 255, 255))
	if tRed == 0 || tGreen == 0 || tBlue == 0 {
		t.Fatalf("TextureCreate failed: r=%d g=%d b=%d", tRed, tGreen, tBlue)
	}
	defer TextureDestroy(tRed)
	defer TextureDestroy(tGreen)
	defer TextureDestroy(tBlue)

	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	u.Rect(0, 0, 128, 64, 0xFF000000, 0xFF000000, 0, 0, 0)
	u.Image(8, 16, 32, 32, tRed, 0xFFFFFFFF, 0)
	u.Image(48, 16, 32, 32, tGreen, 0xFFFFFFFF, 0)
	u.Image(88, 16, 32, 32, tBlue, 0xFFFFFFFF, 0)

	img, err := RenderBuilderImage(u, 128, 64)
	if err != nil {
		t.Fatalf("RenderBuilderImage failed: %v", err)
	}

	checks := []struct {
		name    string
		x, y    int
		r, g, b uint8
	}{
		{"red", 24, 32, 255, 0, 0},
		{"green", 64, 32, 0, 255, 0},
		{"blue", 104, 32, 0, 0, 255},
	}
	for _, tc := range checks {
		c := img.NRGBAAt(tc.x, tc.y)
		if c.R != tc.r || c.G != tc.g || c.B != tc.b {
			t.Errorf("%s tile pixel (%d,%d) = (%d,%d,%d), want (%d,%d,%d)",
				tc.name, tc.x, tc.y, c.R, c.G, c.B, tc.r, tc.g, tc.b)
		}
	}
}

func readHeadlessPPM(t *testing.T, b *Backend) (w, h int, rgb []byte) {
	t.Helper()
	ppmPath := filepath.Join(t.TempDir(), "frame.ppm")
	if err := b.SaveScreenshotPPM(ppmPath); err != nil {
		t.Fatalf("SaveScreenshotPPM failed: %v", err)
	}
	data, err := os.ReadFile(ppmPath)
	if err != nil {
		t.Fatalf("read ppm: %v", err)
	}
	// Parse binary P6 header: "P6\n<w> <h>\n255\n"
	idx := 0
	readTok := func() string {
		for idx < len(data) && (data[idx] == ' ' || data[idx] == '\n' || data[idx] == '\r' || data[idx] == '\t') {
			idx++
		}
		start := idx
		for idx < len(data) && data[idx] != ' ' && data[idx] != '\n' && data[idx] != '\r' && data[idx] != '\t' {
			idx++
		}
		return string(data[start:idx])
	}
	magic := readTok()
	if magic != "P6" {
		t.Fatalf("unexpected ppm magic %q", magic)
	}
	if _, err := fmt.Sscanf(readTok(), "%d", &w); err != nil {
		t.Fatalf("parse w: %v", err)
	}
	if _, err := fmt.Sscanf(readTok(), "%d", &h); err != nil {
		t.Fatalf("parse h: %v", err)
	}
	_ = readTok() // 255
	if idx < len(data) && (data[idx] == '\n' || data[idx] == ' ' || data[idx] == '\r') {
		idx++
	}
	rgb = bytes.Clone(data[idx:])
	if len(rgb) < w*h*3 {
		t.Fatalf("ppm rgb truncated: got %d want %d", len(rgb), w*h*3)
	}
	return w, h, rgb
}

func TestImageOverscanNegativeOffsetAndPartialDirtyRect(t *testing.T) {
	const (
		fbW, fbH = 256, 192
		texW     = 200
		texH     = 200
		clipX    = 40
		clipY    = 30
		clipW    = 120
		clipH    = 100
		offX     = 37
		offY     = 29
		cmdX     = clipX - offX
		cmdY     = clipY - offY
		hovX     = 92
		hovY     = 72
		hovW     = 16
		hovH     = 16
	)

	rgba := make([]byte, texW*texH*4)
	for y := 0; y < texH; y++ {
		for x := 0; x < texW; x++ {
			i := (y*texW + x) * 4
			rgba[i+0] = uint8(x)
			rgba[i+1] = uint8(y)
			rgba[i+2] = uint8(x ^ y)
			rgba[i+3] = 255
		}
	}
	tid := TextureCreate(texW, texH, rgba)
	if tid == 0 {
		t.Fatal("TextureCreate failed")
	}
	defer TextureDestroy(tid)

	b, err := Open(OpenOptions{Backend: "headless", Width: fbW, Height: fbH, Title: "overscan", Threads: 2, ScaleOverride: 1.0})
	if err != nil {
		t.Fatalf("Open headless failed: %v", err)
	}
	defer b.Close()

	u := NewUIBuilder(1.0)
	renderFrame := func(drawHover bool) {
		u.Reset(1.0)
		u.Rect(0, 0, fbW, fbH, 0xFF101218, 0xFF101218, 0, 0, 0)
		u.PushClip(clipX, clipY, clipW, clipH)
		u.Image(float32(cmdX), float32(cmdY), texW, texH, tid, 0xFFFFFFFF, 0)
		if drawHover {
			u.Rect(hovX, hovY, hovW, hovH, 0xFFFFFFFF, 0xFFFFFFFF, 0, 0, 0)
		}
		u.PopClip()
		b.Render(u)
	}

	checkPixels := func(label string, expectHover bool) {
		t.Helper()
		w, _, rgb := readHeadlessPPM(t, b)
		for y := clipY; y < clipY+clipH; y++ {
			for x := clipX; x < clipX+clipW; x++ {
				inHover := expectHover && x >= hovX && x < hovX+hovW && y >= hovY && y < hovY+hovH
				p := (y*w + x) * 3
				if inHover {
					continue
				}
				tx := x - cmdX
				ty := y - cmdY
				wr, wg, wb := uint8(tx), uint8(ty), uint8(tx^ty)
				if rgb[p] != wr || rgb[p+1] != wg || rgb[p+2] != wb {
					t.Fatalf("%s: pixel (%d,%d) got RGB(%d,%d,%d), want exact texel (%d,%d) RGB(%d,%d,%d)",
						label, x, y, rgb[p], rgb[p+1], rgb[p+2], tx, ty, wr, wg, wb)
				}
			}
		}
	}

	renderFrame(false)
	checkPixels("frame1_initial", false)
	renderFrame(true)
	checkPixels("frame2_hover_center_dirty", true)
	renderFrame(false)
	checkPixels("frame3_hover_removed", false)
}

func TestImageInPlaceUpdateAndReuseInvalidatesFullRect(t *testing.T) {
	const (
		fbW, fbH = 256, 192
		imgX     = 32
		imgY     = 32
		imgW     = 192
		imgH     = 128
		hovX     = 120
		hovY     = 90
		hovW     = 12
		hovH     = 12
	)

	colorA := makeSolidRGBA(imgW, imgH, 0x20, 0x40, 0x80, 255)
	colorB := makeSolidRGBA(imgW, imgH, 0xD0, 0x50, 0x20, 255)
	colorC := makeSolidRGBA(imgW, imgH, 0x20, 0xB0, 0x60, 255)

	tid := TextureCreate(imgW, imgH, colorA)
	if tid == 0 {
		t.Fatal("TextureCreate failed")
	}
	defer func() {
		if tid != 0 {
			TextureDestroy(tid)
		}
	}()

	b, err := Open(OpenOptions{Backend: "headless", Width: fbW, Height: fbH, Title: "tex_update", Threads: 2, ScaleOverride: 1.0})
	if err != nil {
		t.Fatalf("Open headless failed: %v", err)
	}
	defer b.Close()

	u := NewUIBuilder(1.0)
	renderFrame := func(curTID uint32, drawHover bool) FrameStats {
		u.Reset(1.0)
		u.Rect(0, 0, fbW, fbH, 0xFF000000, 0xFF000000, 0, 0, 0)
		u.Image(imgX, imgY, imgW, imgH, curTID, 0xFFFFFFFF, 0)
		if drawHover {
			u.Rect(hovX, hovY, hovW, hovH, 0xFFFFFFFF, 0xFFFFFFFF, 0, 0, 0)
		}
		return b.Render(u)
	}

	checkSolid := func(label string, r, g, bl uint8) {
		t.Helper()
		w, _, rgb := readHeadlessPPM(t, b)
		for y := imgY; y < imgY+imgH; y++ {
			for x := imgX; x < imgX+imgW; x++ {
				if x >= hovX && x < hovX+hovW && y >= hovY && y < hovY+hovH {
					continue
				}
				p := (y*w + x) * 3
				if rgb[p] != r || rgb[p+1] != g || rgb[p+2] != bl {
					t.Fatalf("%s: pixel (%d,%d) got RGB(%d,%d,%d), want RGB(%d,%d,%d)",
						label, x, y, rgb[p], rgb[p+1], rgb[p+2], r, g, bl)
				}
			}
		}
	}

	// Frame 1: color A
	renderFrame(tid, false)
	checkSolid("initial_colorA", 0x20, 0x40, 0x80)

	// Frame 2: in-place TextureUpdate to color B + small center hover rect
	if !TextureUpdate(tid, imgW, imgH, colorB) {
		t.Fatal("TextureUpdate failed")
	}
	st := renderFrame(tid, true)
	if st.DirtyX > imgX || st.DirtyY > imgY || st.DirtyX+st.DirtyW < imgX+imgW || st.DirtyY+st.DirtyH < imgY+imgH {
		t.Fatalf("TextureUpdate dirty rect (%d,%d %dx%d) does not cover full image (%d,%d %dx%d)",
			st.DirtyX, st.DirtyY, st.DirtyW, st.DirtyH, imgX, imgY, imgW, imgH)
	}
	checkSolid("in_place_update_colorB", 0xD0, 0x50, 0x20)

	// Frame 3: destroy + recreate (same texID slot reused) to color C + center hover rect
	oldTID := tid
	TextureDestroy(tid)
	tid = TextureCreate(imgW, imgH, colorC)
	if tid != oldTID {
		t.Fatalf("expected reused texID %d, got %d", oldTID, tid)
	}
	st = renderFrame(tid, true)
	if st.DirtyX > imgX || st.DirtyY > imgY || st.DirtyX+st.DirtyW < imgX+imgW || st.DirtyY+st.DirtyH < imgY+imgH {
		t.Fatalf("reused texID dirty rect (%d,%d %dx%d) does not cover full image (%d,%d %dx%d)",
			st.DirtyX, st.DirtyY, st.DirtyW, st.DirtyH, imgX, imgY, imgW, imgH)
	}
	checkSolid("reused_tid_colorC", 0x20, 0xB0, 0x60)
}
