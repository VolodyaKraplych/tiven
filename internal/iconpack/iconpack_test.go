package iconpack

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func makeTestPNG(t *testing.T, sz int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, sz, sz))
	for y := range sz {
		for x := range sz {
			c := color.RGBA{R: 0x11, G: 0x12, B: 0x14, A: 0xFF}
			if x > sz/4 && x < sz*3/4 && y > sz/4 && y < sz*3/4 {
				c = color.RGBA{R: 0xE5, G: 0x9A, B: 0x38, A: 0xFF}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestEncodeICOAndGenerate(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "icon.png")
	if err := os.WriteFile(inPath, makeTestPNG(t, 128), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "assets")
	files, err := Generate(Options{
		InputPath: inPath,
		OutDir:    outDir,
		Name:      "demoapp",
		AppID:     "dev.demo.app",
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if len(files) < 12 {
		t.Fatalf("expected >=12 generated assets, got %d", len(files))
	}

	icoBytes, err := os.ReadFile(filepath.Join(outDir, "windows", "demoapp.ico"))
	if err != nil {
		t.Fatalf("missing .ico: %v", err)
	}
	if len(icoBytes) < 6+16*4 {
		t.Fatalf("ico too small: %d bytes", len(icoBytes))
	}
	typ := binary.LittleEndian.Uint16(icoBytes[2:4])
	cnt := binary.LittleEndian.Uint16(icoBytes[4:6])
	if typ != 1 || cnt != 4 {
		t.Fatalf("invalid ICO header: type=%d count=%d", typ, cnt)
	}
	for _, rel := range []string{
		"windows/demoapp.rc",
		"linux/dev.demo.app.desktop",
		"linux/hicolor/256x256/apps/dev.demo.app.png",
		"android/mipmap-xxxhdpi/ic_launcher.png",
		"android/mipmap-anydpi-v26/ic_launcher.xml",
	} {
		if _, err := os.Stat(filepath.Join(outDir, rel)); err != nil {
			t.Fatalf("expected generated file %s: %v", rel, err)
		}
	}
}
