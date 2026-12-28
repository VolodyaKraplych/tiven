#ifndef TIVEN_H
#define TIVEN_H

#include <stdint.h>
#include <stddef.h>

#ifdef __cplusplus
extern "C" {
#endif

/* Draw command kinds (matches Go render.DrawCmd and internal ui_common.h DrawCmd). */
#define TIVEN_CMD_RECT 0
#define TIVEN_CMD_TEXT 1
#define TIVEN_CMD_CLIP_PUSH 2
#define TIVEN_CMD_CLIP_POP 3
#define TIVEN_CMD_SCROLL_BLIT 4
#define TIVEN_CMD_IMAGE 5
#define TIVEN_CMD_LINE 6
#define TIVEN_CMD_TEXT_SDF 7
#define TIVEN_CMD_SHADOW 8
#define TIVEN_CMD_GLASS 9

/* Built-in font slot IDs. */
#define TIVEN_FONT_SANS 0
#define TIVEN_FONT_BOLD 1
#define TIVEN_FONT_MONO 2

/* Strictly 40-byte pointer-free POD command struct (ABI-verified against Go render.DrawCmd). */
typedef struct tiven_draw_cmd {
  int32_t kind;
  float x;
  float y;
  float w;
  float h;
  uint32_t color;        /* ARGB color (or tint for TIVEN_CMD_IMAGE) */
  uint32_t color2;       /* gradient bottom color, text offset, or tex_id */
  uint32_t border_color; /* border ARGB or text byte length */
  float radius;          /* corner radius (or scroll deltaY for SCROLL_BLIT) */
  float border_w;        /* border thickness or blur radius for SHADOW */
} tiven_draw_cmd;

/* Read-only view of the recorded command buffer for custom GPU renderers (Mode 1). */
typedef struct tiven_cmd_list {
  const tiven_draw_cmd *cmds;
  int32_t cmd_count;
  const uint8_t *text_utf8;
  int32_t text_len;
} tiven_cmd_list;

/* Per-frame rasterization statistics returned by tiven_render_rgba (Mode 2). */
typedef struct tiven_frame_stats {
  int32_t dirty_tiles;
  int32_t total_tiles;
  int32_t scroll_saved_tiles;
  int32_t dirty_x;
  int32_t dirty_y;
  int32_t dirty_w;
  int32_t dirty_h;
  double render_ms;
  double present_ms;
} tiven_frame_stats;

typedef struct tiven_ctx tiven_ctx;

/* Global font engine lifecycle (call once per process or before creating contexts). */
void tiven_init(void);
void tiven_shutdown(void);

/* Context lifecycle & sizing. */
tiven_ctx *tiven_create(int32_t width, int32_t height, int32_t threads, float scale);
void tiven_destroy(tiven_ctx *ctx);
void tiven_resize(tiven_ctx *ctx, int32_t width, int32_t height, float scale);

/* Frame command recording (reuses internal buffers after warmup). */
void tiven_begin_frame(tiven_ctx *ctx);
void tiven_rect(tiven_ctx *ctx, float x, float y, float w, float h, uint32_t c1, uint32_t c2,
                uint32_t border, float radius, float border_w);
void tiven_text(tiven_ctx *ctx, float x, float y, int32_t font_id, int32_t px_size, uint32_t color,
                const char *utf8, int32_t len);
void tiven_line(tiven_ctx *ctx, float x0, float y0, float x1, float y1, float thickness,
                uint32_t color);
void tiven_shadow(tiven_ctx *ctx, float x, float y, float w, float h, float radius, float blur,
                  uint32_t color);
void tiven_glass(tiven_ctx *ctx, float x, float y, float w, float h, uint32_t tint, uint32_t sheen,
                 uint32_t border, float radius, float border_w);
void tiven_image(tiven_ctx *ctx, float x, float y, float w, float h, uint32_t tex_id, uint32_t tint,
                 float radius);
void tiven_push_clip(tiven_ctx *ctx, float x, float y, float w, float h);
void tiven_pop_clip(tiven_ctx *ctx);
void tiven_end_frame(tiven_ctx *ctx);

/* Mode 1: Retrieve the flat command buffer + UTF-8 text buffer for custom engines. */
tiven_cmd_list tiven_get_cmds(const tiven_ctx *ctx);

/* Mode 2: Render into the context's internal CPU SIMD buffer (0xAARRGGBB / XRGB pixels).
 * Suitable for direct upload to Raylib UpdateTexture, OpenGL, Vulkan, or D3D textures. */
const uint32_t *tiven_render_rgba(tiven_ctx *ctx, int32_t *out_width, int32_t *out_height,
                                  int32_t *out_stride_px, tiven_frame_stats *out_stats);

/* Lightweight geometry and input state for pure-C interactive overlays. */
typedef struct tiven_rect_f {
  float x;
  float y;
  float w;
  float h;
} tiven_rect_f;

typedef struct tiven_input {
  float mouse_x;
  float mouse_y;
  int32_t mouse_down;
  int32_t clicked;
  int32_t right_clicked;
  int32_t scroll_y;
  int32_t key_pressed;
  int32_t mods;
} tiven_input;

/* Shared RGBA texture cache helpers (returns 0 on failure). */
uint32_t tiven_texture_create(int32_t width, int32_t height, const uint8_t *rgba);
void tiven_texture_destroy(uint32_t tex_id);

/* Rect layout and hit-test helpers for pure-C HUDs and debug panels. */
int32_t tiven_rect_contains(tiven_rect_f r, float x, float y);
tiven_rect_f tiven_rect_inset(tiven_rect_f r, float pad);
void tiven_rect_split_h(tiven_rect_f r, float left_w, float gap, tiven_rect_f *out_left,
                        tiven_rect_f *out_right);
void tiven_rect_split_v(tiven_rect_f r, float top_h, float gap, tiven_rect_f *out_top,
                        tiven_rect_f *out_bottom);
int32_t tiven_hit_test(tiven_rect_f r, const tiven_input *in, int32_t *out_hovered);
int32_t tiven_button(tiven_ctx *ctx, tiven_rect_f r, const char *label, int32_t primary,
                     const tiven_input *in);

/* Text measurement and optional PPM snapshot export. */
void tiven_measure_text(const char *utf8, int32_t len, int32_t font_id, int32_t px_size,
                        float *out_w, float *out_h);
int32_t tiven_save_ppm(const tiven_ctx *ctx, const char *path);

#ifdef __cplusplus
}
#endif

#endif /* TIVEN_H */
