//go:build cgo

package render

/*
#include "csrc/common/ui_common.h"
#include "csrc/vulkan/backend_vulkan.h"
#include "../../include/tiven.h"
#include <stddef.h>

static inline size_t abi_sizeof_drawcmd(void) { return sizeof(DrawCmd); }
static inline size_t abi_off_kind(void)         { return offsetof(DrawCmd, kind); }
static inline size_t abi_off_x(void)            { return offsetof(DrawCmd, x); }
static inline size_t abi_off_y(void)            { return offsetof(DrawCmd, y); }
static inline size_t abi_off_w(void)            { return offsetof(DrawCmd, w); }
static inline size_t abi_off_h(void)            { return offsetof(DrawCmd, h); }
static inline size_t abi_off_color(void)        { return offsetof(DrawCmd, color); }
static inline size_t abi_off_color2(void)       { return offsetof(DrawCmd, color2); }
static inline size_t abi_off_border_color(void) { return offsetof(DrawCmd, border_color); }
static inline size_t abi_off_radius(void)       { return offsetof(DrawCmd, radius); }
static inline size_t abi_off_border_w(void)     { return offsetof(DrawCmd, border_w); }

static inline size_t tiven_abi_sizeof_drawcmd(void) { return sizeof(tiven_draw_cmd); }
static inline size_t tiven_abi_off_kind(void)         { return offsetof(tiven_draw_cmd, kind); }
static inline size_t tiven_abi_off_x(void)            { return offsetof(tiven_draw_cmd, x); }
static inline size_t tiven_abi_off_y(void)            { return offsetof(tiven_draw_cmd, y); }
static inline size_t tiven_abi_off_w(void)            { return offsetof(tiven_draw_cmd, w); }
static inline size_t tiven_abi_off_h(void)            { return offsetof(tiven_draw_cmd, h); }
static inline size_t tiven_abi_off_color(void)        { return offsetof(tiven_draw_cmd, color); }
static inline size_t tiven_abi_off_color2(void)       { return offsetof(tiven_draw_cmd, color2); }
static inline size_t tiven_abi_off_border_color(void) { return offsetof(tiven_draw_cmd, border_color); }
static inline size_t tiven_abi_off_radius(void)       { return offsetof(tiven_draw_cmd, radius); }
static inline size_t tiven_abi_off_border_w(void)     { return offsetof(tiven_draw_cmd, border_w); }

static inline size_t   vk_abi_sizeof_inst(void)           { return sizeof(VkGpuInstance); }
static inline size_t   vk_abi_off_x(void)                 { return offsetof(VkGpuInstance, x); }
static inline size_t   vk_abi_off_cx0(void)               { return offsetof(VkGpuInstance, cx0); }
static inline size_t   vk_abi_off_p0(void)                { return offsetof(VkGpuInstance, p0); }
static inline size_t   vk_abi_off_c1(void)                { return offsetof(VkGpuInstance, c1_abgr); }
static inline size_t   vk_abi_off_meta(void)              { return offsetof(VkGpuInstance, meta); }
static inline uint32_t vk_abi_pack_argb(uint32_t argb)    { return vk_pack_argb_to_abgr(argb); }
*/
import "C"

type drawCmdABILayout struct {
	size           uintptr
	offKind        uintptr
	offX           uintptr
	offY           uintptr
	offW           uintptr
	offH           uintptr
	offColor       uintptr
	offColor2      uintptr
	offBorderColor uintptr
	offRadius      uintptr
	offBorderW     uintptr
}

func cDrawCmdABI() drawCmdABILayout {
	return drawCmdABILayout{
		size:           uintptr(C.abi_sizeof_drawcmd()),
		offKind:        uintptr(C.abi_off_kind()),
		offX:           uintptr(C.abi_off_x()),
		offY:           uintptr(C.abi_off_y()),
		offW:           uintptr(C.abi_off_w()),
		offH:           uintptr(C.abi_off_h()),
		offColor:       uintptr(C.abi_off_color()),
		offColor2:      uintptr(C.abi_off_color2()),
		offBorderColor: uintptr(C.abi_off_border_color()),
		offRadius:      uintptr(C.abi_off_radius()),
		offBorderW:     uintptr(C.abi_off_border_w()),
	}
}

func cTivenDrawCmdABI() drawCmdABILayout {
	return drawCmdABILayout{
		size:           uintptr(C.tiven_abi_sizeof_drawcmd()),
		offKind:        uintptr(C.tiven_abi_off_kind()),
		offX:           uintptr(C.tiven_abi_off_x()),
		offY:           uintptr(C.tiven_abi_off_y()),
		offW:           uintptr(C.tiven_abi_off_w()),
		offH:           uintptr(C.tiven_abi_off_h()),
		offColor:       uintptr(C.tiven_abi_off_color()),
		offColor2:      uintptr(C.tiven_abi_off_color2()),
		offBorderColor: uintptr(C.tiven_abi_off_border_color()),
		offRadius:      uintptr(C.tiven_abi_off_radius()),
		offBorderW:     uintptr(C.tiven_abi_off_border_w()),
	}
}

type vkGpuInstABILayout struct {
	size    uintptr
	offX    uintptr
	offCX0  uintptr
	offP0   uintptr
	offC1   uintptr
	offMeta uintptr
}

func cVkGpuInstABI() vkGpuInstABILayout {
	return vkGpuInstABILayout{
		size:    uintptr(C.vk_abi_sizeof_inst()),
		offX:    uintptr(C.vk_abi_off_x()),
		offCX0:  uintptr(C.vk_abi_off_cx0()),
		offP0:   uintptr(C.vk_abi_off_p0()),
		offC1:   uintptr(C.vk_abi_off_c1()),
		offMeta: uintptr(C.vk_abi_off_meta()),
	}
}

func cVkPackARGBToABGR(argb uint32) uint32 {
	return uint32(C.vk_abi_pack_argb(C.uint32_t(argb)))
}
