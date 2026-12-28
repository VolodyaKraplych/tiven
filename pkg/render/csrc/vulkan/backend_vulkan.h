#ifndef BACKEND_VULKAN_H
#define BACKEND_VULKAN_H

#include <stdint.h>

/* Wayland Vulkan presenter loaded via dlopen("libvulkan.so.1").
   Uses an embedded SPIR-V 1.0 instanced SDF pipeline and 64-byte VkGpuInstance records. */

typedef struct VkWaylandCtx VkWaylandCtx;

/* Compact 64-byte std430 instance record (1 CPU cache line, 4 x vec4/uvec4). */
typedef struct {
  float x, y, w, h;                         /* offset 0:  bbox in physical px */
  float cx0, cy0, cx1, cy1;                 /* offset 16: active clip rect */
  float p0, p1, p2, p3;                     /* offset 32: mode-specific params / UVs */
  uint32_t c1_abgr, c2_abgr, bc_abgr, meta; /* offset 48: packed ABGR8 (or float bits) + meta */
} VkGpuInstance;

#if defined(__STDC_VERSION__) && __STDC_VERSION__ >= 201112L
_Static_assert(sizeof(VkGpuInstance) == 64, "VkGpuInstance must be exactly 64 bytes");
#endif

/* L1 record of texture transitions so submission never reads back WC VRAM. */
typedef struct {
  int inst_idx;
  uint32_t tid;
} VkImgSpan;

/* Convert 0xAARRGGBB -> little-endian 0xAABBGGRR for GLSL unpackUnorm4x8(). */
static inline uint32_t vk_pack_argb_to_abgr(uint32_t argb) {
  return (argb & 0xFF00FF00u) | ((argb & 0x00FF0000u) >> 16) | ((argb & 0x000000FFu) << 16);
}

VkWaylandCtx *vk_wl_create(void *wl_display, void *wl_surface, int width, int height, int vsync,
                           char *err_buf, int err_len);
void vk_wl_destroy(VkWaylandCtx *vk);
int vk_wl_resize(VkWaylandCtx *vk, int width, int height);
int vk_wl_set_vsync(VkWaylandCtx *vk, int vsync);
int vk_wl_present_xrgb_dirty(VkWaylandCtx *vk, const uint32_t *pixels, int stride_px, int width,
                             int height, int dirty_x, int dirty_y, int dirty_w, int dirty_h);
const char *vk_wl_device_name(VkWaylandCtx *vk);
const char *vk_wl_mode_desc(VkWaylandCtx *vk);
int vk_wl_has_spirv_pipeline(VkWaylandCtx *vk);
int vk_wl_has_sdf_pipeline(VkWaylandCtx *vk);

VkGpuInstance *vk_wl_begin_sdf_frame(VkWaylandCtx *vk, int max_inst, int width, int height,
                                     uint32_t *out_slot, uint32_t *out_img_idx);
int vk_wl_submit_sdf_frame(VkWaylandCtx *vk, uint32_t slot, uint32_t img_idx, int draw_count,
                           int first_glass, const VkImgSpan *img_spans, int img_span_count,
                           const uint32_t *used_tids, int used_tid_count, const uint8_t *font_atlas,
                           int atlas_w, int atlas_h, int atlas_dy0, int atlas_dy1,
                           uint64_t atlas_ver, int *out_drawn);

#endif /* BACKEND_VULKAN_H */
