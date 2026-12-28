//go:build cgo

package render

import (
	"testing"
	"unsafe"
)

func assertDrawCmdLayout(t *testing.T, label string, c drawCmdABILayout) {
	t.Helper()
	var d DrawCmd

	if got := unsafe.Sizeof(d); got != 40 {
		t.Fatalf("unsafe.Sizeof(DrawCmd{}) = %d, want 40", got)
	}
	if got := unsafe.Sizeof(d); got != c.size {
		t.Fatalf("Go DrawCmd size = %d, %s size = %d", got, label, c.size)
	}

	checks := []struct {
		name string
		goOf uintptr
		cOf  uintptr
	}{
		{"Kind", unsafe.Offsetof(d.Kind), c.offKind},
		{"X", unsafe.Offsetof(d.X), c.offX},
		{"Y", unsafe.Offsetof(d.Y), c.offY},
		{"W", unsafe.Offsetof(d.W), c.offW},
		{"H", unsafe.Offsetof(d.H), c.offH},
		{"Color", unsafe.Offsetof(d.Color), c.offColor},
		{"Color2", unsafe.Offsetof(d.Color2), c.offColor2},
		{"BorderColor", unsafe.Offsetof(d.BorderColor), c.offBorderColor},
		{"Radius", unsafe.Offsetof(d.Radius), c.offRadius},
		{"BorderW", unsafe.Offsetof(d.BorderW), c.offBorderW},
	}
	for _, tc := range checks {
		if tc.goOf != tc.cOf {
			t.Errorf("%s field %s offset mismatch: Go=%d, C=%d", label, tc.name, tc.goOf, tc.cOf)
		}
	}
}

func TestDrawCmdABILayout(t *testing.T) {
	assertDrawCmdLayout(t, "ui_common.h DrawCmd", cDrawCmdABI())
}

func TestTivenDrawCmdABILayout(t *testing.T) {
	assertDrawCmdLayout(t, "include/tiven.h tiven_draw_cmd", cTivenDrawCmdABI())
}

func TestVkGpuInstanceLayoutAndColorPack(t *testing.T) {
	ab := cVkGpuInstABI()
	if ab.size != 64 {
		t.Fatalf("sizeof(VkGpuInstance) = %d, want 64", ab.size)
	}
	if ab.offX != 0 || ab.offCX0 != 16 || ab.offP0 != 32 || ab.offC1 != 48 || ab.offMeta != 60 {
		t.Fatalf("VkGpuInstance std430 offsets mismatch: x=%d cx0=%d p0=%d c1=%d meta=%d",
			ab.offX, ab.offCX0, ab.offP0, ab.offC1, ab.offMeta)
	}

	cases := []struct {
		name string
		argb uint32
		abgr uint32
	}{
		{"red", 0xFFFF0000, 0xFF0000FF},
		{"green", 0xFF00FF00, 0xFF00FF00},
		{"blue", 0xFF0000FF, 0xFFFF0000},
		{"alpha_mixed", 0x80112233, 0x80332211},
	}
	for _, tc := range cases {
		if got := cVkPackARGBToABGR(tc.argb); got != tc.abgr {
			t.Errorf("vk_pack_argb_to_abgr(%s 0x%08X) = 0x%08X, want 0x%08X", tc.name, tc.argb, got, tc.abgr)
		}
	}
}
