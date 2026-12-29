//go:build cgo

package render

import "testing"

const (
	testWlMax    uint32 = 1
	testWlFull   uint32 = 2
	testWlResize uint32 = 3
	testWlTileL  uint32 = 5
	testWlTileR  uint32 = 6
	testDecorAut int    = 0
	testDecorNon int    = 3
)

func TestWlStateMaximizeUnmaximizeRestore(t *testing.T) {
	h := newWlStateHarness(1024, 720, 400, 300, testDecorAut, 0)

	// Normal -> maximized (1920x1080) -> unmaximized (0x0) restores 1024x720.
	s := h.configure(1920, 1080, testWlMax)
	if s.geomW != 1920 || s.geomH != 1080 || !s.isMaximized {
		t.Fatalf("maximized got %dx%d max=%v", s.geomW, s.geomH, s.isMaximized)
	}
	if s.savedNormalW != 1024 || s.savedNormalH != 720 {
		t.Fatalf("saved normal corrupted while maximized: %dx%d", s.savedNormalW, s.savedNormalH)
	}
	s = h.configure(0, 0)
	if s.geomW != 1024 || s.geomH != 720 || s.isMaximized {
		t.Fatalf("unmaximize(0x0) got %dx%d max=%v, want 1024x720", s.geomW, s.geomH, s.isMaximized)
	}

	// Normal -> maximized -> unmaximized (non-zero 960x640) adopts compositor size and updates saved normal.
	h.configure(1920, 1080, testWlMax)
	s = h.configure(960, 640)
	if s.geomW != 960 || s.geomH != 640 || s.savedNormalW != 960 || s.savedNormalH != 640 {
		t.Fatalf("unmaximize(non-zero) got %dx%d saved=%dx%d", s.geomW, s.geomH, s.savedNormalW, s.savedNormalH)
	}
}

func TestWlStateTiledAndFullscreenPreserveNormal(t *testing.T) {
	h := newWlStateHarness(900, 600, 320, 240, testDecorAut, 0)

	// normal -> tiled -> maximized -> unmaximized (0x0) must restore 900x600.
	s := h.configure(960, 1040, testWlTileL, testWlTileR)
	if s.savedNormalW != 900 || s.savedNormalH != 600 {
		t.Fatalf("tiled overwrote saved normal: %dx%d", s.savedNormalW, s.savedNormalH)
	}
	h.configure(1920, 1080, testWlMax)
	s = h.configure(0, 0)
	if s.geomW != 900 || s.geomH != 600 {
		t.Fatalf("after tiled+maximized unmaximize got %dx%d, want 900x600", s.geomW, s.geomH)
	}

	// normal -> fullscreen -> unfullscreen (0x0) must restore 900x600.
	s = h.configure(2560, 1440, testWlFull)
	if s.savedNormalW != 900 || s.savedNormalH != 600 {
		t.Fatalf("fullscreen overwrote saved normal: %dx%d", s.savedNormalW, s.savedNormalH)
	}
	s = h.configure(0, 0)
	if s.geomW != 900 || s.geomH != 600 {
		t.Fatalf("after fullscreen unfullscreen got %dx%d, want 900x600", s.geomW, s.geomH)
	}
}

func TestWlStateMinSizeClampAndZeroGuards(t *testing.T) {
	h := newWlStateHarness(800, 600, 400, 300, testDecorAut, 0)

	// Resizing smaller than min_size clamps to 400x300.
	s := h.configure(120, 80, testWlResize)
	if s.geomW != 400 || s.geomH != 300 {
		t.Fatalf("clamp got %dx%d, want 400x300", s.geomW, s.geomH)
	}
	// Negative / zero configure while normal preserves current size.
	s = h.configure(-50, 0)
	if s.geomW != 400 || s.geomH != 300 {
		t.Fatalf("negative/zero guard got %dx%d, want 400x300", s.geomW, s.geomH)
	}
}

func TestWlStateMaxSizeClampAndFixedSize(t *testing.T) {
	h := newWlStateHarness(800, 600, 400, 300, testDecorAut, 0)
	h.setMaxSize(1024, 768)

	// Resizing larger than max_size clamps to 1024x768.
	s := h.configure(1600, 1200, testWlResize)
	if s.geomW != 1024 || s.geomH != 768 {
		t.Fatalf("max clamp got %dx%d, want 1024x768", s.geomW, s.geomH)
	}

	// Clearing max size allows larger configure again.
	h.setMaxSize(0, 0)
	s = h.configure(1400, 900, testWlResize)
	if s.geomW != 1400 || s.geomH != 900 {
		t.Fatalf("unconstrained got %dx%d, want 1400x900", s.geomW, s.geomH)
	}

	// Locking resizable=false pins min == max == current size and blocks maximize/resize.
	h.setResizable(false)
	s = h.configure(1920, 1080, testWlMax)
	if s.resizable || s.isMaximized {
		t.Fatalf("fixed-size expected resizable=false isMaximized=false, got resizable=%v max=%v", s.resizable, s.isMaximized)
	}
	if s.minW != 1400 || s.maxW != 1400 || s.minH != 900 || s.maxH != 900 {
		t.Fatalf("fixed-size bounds got min=%dx%d max=%dx%d, want 1400x900", s.minW, s.minH, s.maxW, s.maxH)
	}
	if s.geomW != 1400 || s.geomH != 900 {
		t.Fatalf("fixed-size configure mutated geometry to %dx%d, want 1400x900", s.geomW, s.geomH)
	}
}

func TestWlStateDecorationAndScaleGeometry(t *testing.T) {
	h := newWlStateHarness(1000, 600, 320, 240, testDecorAut, 0)

	// KDE KWin SERVER_SIDE (mode 2) -> is_csd = false, content_top = 0.
	s := h.setDecor(2)
	if s.isCSD || s.contentTop != 0 {
		t.Fatalf("SSD mode expected is_csd=false content_top=0, got %v/%d", s.isCSD, s.contentTop)
	}

	// GNOME / CLIENT_SIDE (mode 1) -> is_csd = true, content_top = 36.
	s = h.setDecor(1)
	if !s.isCSD || s.contentTop != 36 {
		t.Fatalf("CSD mode expected is_csd=true content_top=36, got %v/%d", s.isCSD, s.contentTop)
	}

	// DecorNone forces is_csd=false even if compositor sends mode 1.
	hn := newWlStateHarness(1000, 600, 320, 240, testDecorNon, 0)
	sn := hn.setDecor(1)
	if sn.isCSD || sn.contentTop != 0 {
		t.Fatalf("DecorNone expected is_csd=false, got %v", sn.isCSD)
	}

	// Fractional scale 1.25 (150/120), 1.5 (180/120), integer 2.0 <-> 1.0:
	// window_geometry stays logical (1000x600) while physical buffer dims scale cleanly.
	cases := []struct {
		scale120 uint32
		scale    float32
		wantW    int
		wantH    int
	}{
		{120, 1.0, 1000, 600},
		{150, 1.25, 1250, 750},
		{180, 1.5, 1500, 900},
		{240, 2.0, 2000, 1200},
		{120, 1.0, 1000, 600},
	}
	for _, tc := range cases {
		h.setScale(tc.scale120, tc.scale)
		sc := h.configure(1000, 600)
		if sc.geomW != 1000 || sc.geomH != 600 {
			t.Fatalf("scale %.2f logical geometry mutated to %dx%d", tc.scale, sc.geomW, sc.geomH)
		}
		if sc.physW != tc.wantW || sc.physH != tc.wantH {
			t.Fatalf("scale %.2f phys got %dx%d, want %dx%d", tc.scale, sc.physW, sc.physH, tc.wantW, tc.wantH)
		}
	}
}
