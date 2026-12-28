package render

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"
)

func TestCustomSVGIconsAndFS(t *testing.T) {
	svg := []byte(`<svg viewBox="0 0 32 32"><rect x="4" y="4" width="24" height="24"/><circle cx="16" cy="16" r="6"/><line x1="0" y1="0" x2="32" y2="32"/></svg>`)
	if err := RegisterSVGIconBytes("custom_test_box", svg); err != nil {
		t.Fatalf("RegisterSVGIconBytes failed: %v", err)
	}
	fsys := fstest.MapFS{
		"icons/brand.svg": &fstest.MapFile{
			Data: []byte(`<svg viewBox="0 0 24 24"><path d="M 4 12 L 12 4 L 20 12 L 12 20 Z"/></svg>`),
		},
	}
	n, err := LoadSVGIconsFS(fsys, "icons")
	if err != nil || n != 1 {
		t.Fatalf("LoadSVGIconsFS got n=%d err=%v, want n=1 nil", n, err)
	}

	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	DrawSVGIcon(u, "custom_test_box", 0, 0, 24, 0xFFE59A38)
	if u.CmdCount() == 0 {
		t.Fatal("expected custom_test_box to emit draw commands")
	}
	u.Reset(1.0)
	DrawSVGIcon(u, "brand", 0, 0, 24, 0xFFFFFFFF)
	if u.CmdCount() == 0 {
		t.Fatal("expected brand icon from MapFS to emit draw commands")
	}
}

func TestDecodeAndLoadImageBytes(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	img.SetRGBA(0, 0, color.RGBA{R: 0xE5, G: 0x9A, B: 0x38, A: 0xFF})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	w, h, rgba, err := DecodeImageBytes(buf.Bytes())
	if err != nil {
		t.Fatalf("DecodeImageBytes failed: %v", err)
	}
	if w != 8 || h != 8 || len(rgba) != 8*8*4 {
		t.Fatalf("unexpected decoded image %dx%d (%d bytes)", w, h, len(rgba))
	}
	if rgba[0] != 0xE5 || rgba[1] != 0x9A || rgba[2] != 0x38 || rgba[3] != 0xFF {
		t.Fatalf("unexpected pixel RGBA: %v", rgba[:4])
	}
	tex, err := LoadImageBytes(buf.Bytes())
	if err != nil || tex.ID == 0 {
		t.Fatalf("LoadImageBytes failed: tex=%+v err=%v", tex, err)
	}
	TextureDestroy(tex.ID)
}

func BenchmarkDrawCustomSVGIcon(b *testing.B) {
	RegisterSVGIcon("bench_custom_icon", "M 4 12 L 12 4 L 20 12 L 12 20 Z")
	u := NewUIBuilder(1.0)
	u.Reset(1.0)
	DrawSVGIcon(u, "bench_custom_icon", 0, 0, 24, 0xFFFFFFFF)

	b.ReportAllocs()
	for b.Loop() {
		u.Reset(1.0)
		DrawSVGIcon(u, "bench_custom_icon", 0, 0, 24, 0xFFFFFFFF)
	}
}
