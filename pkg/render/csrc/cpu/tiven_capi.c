#include "../../../../include/tiven.h"
#include "../common/ui_common.h"

#include <math.h>
#include <stddef.h>
#include <stdlib.h>
#include <string.h>

#if defined(__STDC_VERSION__) && __STDC_VERSION__ >= 201112L
_Static_assert(sizeof(tiven_draw_cmd) == 40, "tiven_draw_cmd must be strictly 40 bytes");
_Static_assert(sizeof(tiven_draw_cmd) == sizeof(DrawCmd),
               "tiven_draw_cmd size must match internal DrawCmd");
_Static_assert(offsetof(tiven_draw_cmd, kind) == offsetof(DrawCmd, kind), "offset mismatch: kind");
_Static_assert(offsetof(tiven_draw_cmd, x) == offsetof(DrawCmd, x), "offset mismatch: x");
_Static_assert(offsetof(tiven_draw_cmd, y) == offsetof(DrawCmd, y), "offset mismatch: y");
_Static_assert(offsetof(tiven_draw_cmd, w) == offsetof(DrawCmd, w), "offset mismatch: w");
_Static_assert(offsetof(tiven_draw_cmd, h) == offsetof(DrawCmd, h), "offset mismatch: h");
_Static_assert(offsetof(tiven_draw_cmd, color) == offsetof(DrawCmd, color),
               "offset mismatch: color");
_Static_assert(offsetof(tiven_draw_cmd, color2) == offsetof(DrawCmd, color2),
               "offset mismatch: color2");
_Static_assert(offsetof(tiven_draw_cmd, border_color) == offsetof(DrawCmd, border_color),
               "offset mismatch: border_color");
_Static_assert(offsetof(tiven_draw_cmd, radius) == offsetof(DrawCmd, radius),
               "offset mismatch: radius");
_Static_assert(offsetof(tiven_draw_cmd, border_w) == offsetof(DrawCmd, border_w),
               "offset mismatch: border_w");
#endif

struct tiven_ctx {
  CpuRenderer *renderer;
  int32_t width;
  int32_t height;
  int32_t threads;
  float scale;
  tiven_draw_cmd *cmds;
  int32_t cmd_count;
  int32_t cmd_cap;
  uint8_t *text_buf;
  int32_t text_len;
  int32_t text_cap;
};

static int reserve_cmds(tiven_ctx *ctx, int32_t need) {
  if (need <= ctx->cmd_cap) {
    return 1;
  }
  int32_t new_cap = ctx->cmd_cap > 0 ? ctx->cmd_cap * 2 : 512;
  while (new_cap < need) {
    new_cap *= 2;
  }
  tiven_draw_cmd *p =
      (tiven_draw_cmd *)realloc(ctx->cmds, (size_t)new_cap * sizeof(tiven_draw_cmd));
  if (!p) {
    return 0;
  }
  ctx->cmds = p;
  ctx->cmd_cap = new_cap;
  return 1;
}

static int reserve_text(tiven_ctx *ctx, int32_t need) {
  if (need <= ctx->text_cap) {
    return 1;
  }
  int32_t new_cap = ctx->text_cap > 0 ? ctx->text_cap * 2 : 8192;
  while (new_cap < need) {
    new_cap *= 2;
  }
  uint8_t *p = (uint8_t *)realloc(ctx->text_buf, (size_t)new_cap);
  if (!p) {
    return 0;
  }
  ctx->text_buf = p;
  ctx->text_cap = new_cap;
  return 1;
}

static void push_cmd(tiven_ctx *ctx, const tiven_draw_cmd *cmd) {
  if (!ctx || !reserve_cmds(ctx, ctx->cmd_count + 1)) {
    return;
  }
  ctx->cmds[ctx->cmd_count++] = *cmd;
}

void tiven_init(void) { ui_font_init(); }

void tiven_shutdown(void) {
  ui_texture_shutdown();
  ui_font_shutdown();
}

tiven_ctx *tiven_create(int32_t width, int32_t height, int32_t threads, float scale) {
  if (width <= 0 || height <= 0) {
    return NULL;
  }
  if (threads <= 0) {
    threads = 2;
  }
  if (scale <= 0.1f) {
    scale = 1.0f;
  }
  tiven_ctx *ctx = (tiven_ctx *)calloc(1, sizeof(tiven_ctx));
  if (!ctx) {
    return NULL;
  }
  ctx->width = width;
  ctx->height = height;
  ctx->threads = threads;
  ctx->scale = scale;
  ctx->renderer = cpu_renderer_create(width, height, threads);
  if (!ctx->renderer) {
    free(ctx);
    return NULL;
  }
  (void)reserve_cmds(ctx, 512);
  (void)reserve_text(ctx, 8192);
  return ctx;
}

void tiven_destroy(tiven_ctx *ctx) {
  if (!ctx) {
    return;
  }
  if (ctx->renderer) {
    cpu_renderer_destroy(ctx->renderer);
  }
  free(ctx->cmds);
  free(ctx->text_buf);
  free(ctx);
}

void tiven_resize(tiven_ctx *ctx, int32_t width, int32_t height, float scale) {
  if (!ctx || width <= 0 || height <= 0) {
    return;
  }
  if (scale <= 0.1f) {
    scale = 1.0f;
  }
  ctx->width = width;
  ctx->height = height;
  ctx->scale = scale;
  cpu_renderer_resize(ctx->renderer, width, height);
}

void tiven_begin_frame(tiven_ctx *ctx) {
  if (!ctx) {
    return;
  }
  ctx->cmd_count = 0;
  ctx->text_len = 0;
}

void tiven_rect(tiven_ctx *ctx, float x, float y, float w, float h, uint32_t c1, uint32_t c2,
                uint32_t border, float radius, float border_w) {
  if (!ctx) {
    return;
  }
  float s = ctx->scale;
  tiven_draw_cmd c;
  c.kind = TIVEN_CMD_RECT;
  c.x = x * s;
  c.y = y * s;
  c.w = w * s;
  c.h = h * s;
  c.color = c1;
  c.color2 = c2;
  c.border_color = border;
  c.radius = radius * s;
  c.border_w = border_w * s;
  push_cmd(ctx, &c);
}

void tiven_text(tiven_ctx *ctx, float x, float y, int32_t font_id, int32_t px_size, uint32_t color,
                const char *utf8, int32_t len) {
  if (!ctx || !utf8) {
    return;
  }
  if (len < 0) {
    len = (int32_t)strlen(utf8);
  }
  if (len <= 0) {
    return;
  }
  if (!reserve_text(ctx, ctx->text_len + len)) {
    return;
  }
  float s = ctx->scale;
  float phys_px = floorf((float)px_size * s + 0.5f);
  if (phys_px < 8.0f) {
    phys_px = 8.0f;
  }
  if (phys_px > 96.0f) {
    phys_px = 96.0f;
  }
  uint32_t off = (uint32_t)ctx->text_len;
  memcpy(ctx->text_buf + ctx->text_len, utf8, (size_t)len);
  ctx->text_len += len;

  tiven_draw_cmd c;
  c.kind = TIVEN_CMD_TEXT;
  c.x = x * s;
  c.y = y * s;
  c.w = phys_px;
  c.h = (float)font_id;
  c.color = color;
  c.color2 = off;
  c.border_color = (uint32_t)len;
  c.radius = 0.0f;
  c.border_w = 0.0f;
  push_cmd(ctx, &c);
}

void tiven_line(tiven_ctx *ctx, float x0, float y0, float x1, float y1, float thickness,
                uint32_t color) {
  if (!ctx) {
    return;
  }
  float s = ctx->scale;
  tiven_draw_cmd c;
  c.kind = TIVEN_CMD_LINE;
  c.x = x0 * s;
  c.y = y0 * s;
  c.w = x1 * s;
  c.h = y1 * s;
  c.color = color;
  c.color2 = 0u;
  c.border_color = 0u;
  c.radius = 0.0f;
  c.border_w = thickness * s;
  push_cmd(ctx, &c);
}

void tiven_shadow(tiven_ctx *ctx, float x, float y, float w, float h, float radius, float blur,
                  uint32_t color) {
  if (!ctx) {
    return;
  }
  if (blur < 1.0f) {
    blur = 1.0f;
  }
  float s = ctx->scale;
  tiven_draw_cmd c;
  c.kind = TIVEN_CMD_SHADOW;
  c.x = x * s;
  c.y = y * s;
  c.w = w * s;
  c.h = h * s;
  c.color = color;
  c.color2 = 0u;
  c.border_color = 0u;
  c.radius = radius * s;
  c.border_w = blur * s;
  push_cmd(ctx, &c);
}

void tiven_glass(tiven_ctx *ctx, float x, float y, float w, float h, uint32_t tint, uint32_t sheen,
                 uint32_t border, float radius, float border_w) {
  if (!ctx) {
    return;
  }
  float s = ctx->scale;
  tiven_draw_cmd c;
  c.kind = TIVEN_CMD_GLASS;
  c.x = x * s;
  c.y = y * s;
  c.w = w * s;
  c.h = h * s;
  c.color = tint;
  c.color2 = sheen;
  c.border_color = border;
  c.radius = radius * s;
  c.border_w = border_w * s;
  push_cmd(ctx, &c);
}

void tiven_image(tiven_ctx *ctx, float x, float y, float w, float h, uint32_t tex_id, uint32_t tint,
                 float radius) {
  if (!ctx || tex_id == 0u) {
    return;
  }
  if (tint == 0u) {
    tint = 0xFFFFFFFFu;
  }
  float s = ctx->scale;
  tiven_draw_cmd c;
  c.kind = TIVEN_CMD_IMAGE;
  c.x = x * s;
  c.y = y * s;
  c.w = w * s;
  c.h = h * s;
  c.color = tint;
  c.color2 = tex_id;
  c.border_color = 0u;
  c.radius = radius * s;
  c.border_w = 0.0f;
  push_cmd(ctx, &c);
}

void tiven_push_clip(tiven_ctx *ctx, float x, float y, float w, float h) {
  if (!ctx) {
    return;
  }
  float s = ctx->scale;
  tiven_draw_cmd c;
  c.kind = TIVEN_CMD_CLIP_PUSH;
  c.x = x * s;
  c.y = y * s;
  c.w = w * s;
  c.h = h * s;
  c.color = 0u;
  c.color2 = 0u;
  c.border_color = 0u;
  c.radius = 0.0f;
  c.border_w = 0.0f;
  push_cmd(ctx, &c);
}

void tiven_pop_clip(tiven_ctx *ctx) {
  if (!ctx) {
    return;
  }
  tiven_draw_cmd c;
  memset(&c, 0, sizeof(c));
  c.kind = TIVEN_CMD_CLIP_POP;
  push_cmd(ctx, &c);
}

void tiven_end_frame(tiven_ctx *ctx) { (void)ctx; }

tiven_cmd_list tiven_get_cmds(const tiven_ctx *ctx) {
  tiven_cmd_list out;
  if (!ctx) {
    out.cmds = NULL;
    out.cmd_count = 0;
    out.text_utf8 = NULL;
    out.text_len = 0;
    return out;
  }
  out.cmds = ctx->cmds;
  out.cmd_count = ctx->cmd_count;
  out.text_utf8 = ctx->text_buf;
  out.text_len = ctx->text_len;
  return out;
}

const uint32_t *tiven_render_rgba(tiven_ctx *ctx, int32_t *out_width, int32_t *out_height,
                                  int32_t *out_stride_px, tiven_frame_stats *out_stats) {
  if (!ctx || !ctx->renderer) {
    return NULL;
  }
  UIFrameStats st;
  memset(&st, 0, sizeof(st));
  cpu_renderer_render(ctx->renderer, (const DrawCmd *)ctx->cmds, ctx->cmd_count, ctx->text_buf,
                      ctx->text_len, &st);

  if (out_stats) {
    out_stats->dirty_tiles = st.dirty_tiles;
    out_stats->total_tiles = st.total_tiles;
    out_stats->scroll_saved_tiles = st.scroll_saved_tiles;
    out_stats->dirty_x = st.dirty_x;
    out_stats->dirty_y = st.dirty_y;
    out_stats->dirty_w = st.dirty_w;
    out_stats->dirty_h = st.dirty_h;
    out_stats->render_ms = st.render_ms;
    out_stats->present_ms = st.present_ms;
  }
  int stride_px = 0;
  uint32_t *pixels = cpu_renderer_pixels(ctx->renderer, &stride_px);
  if (out_width) {
    *out_width = ctx->width;
  }
  if (out_height) {
    *out_height = ctx->height;
  }
  if (out_stride_px) {
    *out_stride_px = stride_px;
  }
  return pixels;
}

void tiven_measure_text(const char *utf8, int32_t len, int32_t font_id, int32_t px_size,
                        float *out_w, float *out_h) {
  if (!utf8) {
    if (out_w)
      *out_w = 0.0f;
    if (out_h)
      *out_h = 0.0f;
    return;
  }
  if (len < 0) {
    len = (int32_t)strlen(utf8);
  }
  ui_measure_text(utf8, len, font_id, px_size, out_w, out_h);
}

int32_t tiven_save_ppm(const tiven_ctx *ctx, const char *path) {
  if (!ctx || !ctx->renderer || !path) {
    return -1;
  }
  return cpu_renderer_save_ppm(ctx->renderer, path);
}

uint32_t tiven_texture_create(int32_t width, int32_t height, const uint8_t *rgba) {
  if (width <= 0 || height <= 0 || !rgba) {
    return 0u;
  }
  return ui_texture_create((int)width, (int)height, rgba);
}

void tiven_texture_destroy(uint32_t tex_id) {
  if (tex_id != 0u) {
    ui_texture_destroy(tex_id);
  }
}

int32_t tiven_rect_contains(tiven_rect_f r, float x, float y) {
  return (x >= r.x && x <= r.x + r.w && y >= r.y && y <= r.y + r.h) ? 1 : 0;
}

tiven_rect_f tiven_rect_inset(tiven_rect_f r, float pad) {
  tiven_rect_f out;
  out.x = r.x + pad;
  out.y = r.y + pad;
  out.w = r.w - pad * 2.0f;
  out.h = r.h - pad * 2.0f;
  if (out.w < 0.0f)
    out.w = 0.0f;
  if (out.h < 0.0f)
    out.h = 0.0f;
  return out;
}

void tiven_rect_split_h(tiven_rect_f r, float left_w, float gap, tiven_rect_f *out_left,
                        tiven_rect_f *out_right) {
  if (left_w < 0.0f)
    left_w = 0.0f;
  if (left_w > r.w)
    left_w = r.w;
  if (gap < 0.0f)
    gap = 0.0f;
  if (out_left) {
    out_left->x = r.x;
    out_left->y = r.y;
    out_left->w = left_w;
    out_left->h = r.h;
  }
  if (out_right) {
    float rx = r.x + left_w + gap;
    float rw = r.w - left_w - gap;
    if (rw < 0.0f)
      rw = 0.0f;
    out_right->x = rx;
    out_right->y = r.y;
    out_right->w = rw;
    out_right->h = r.h;
  }
}

void tiven_rect_split_v(tiven_rect_f r, float top_h, float gap, tiven_rect_f *out_top,
                        tiven_rect_f *out_bottom) {
  if (top_h < 0.0f)
    top_h = 0.0f;
  if (top_h > r.h)
    top_h = r.h;
  if (gap < 0.0f)
    gap = 0.0f;
  if (out_top) {
    out_top->x = r.x;
    out_top->y = r.y;
    out_top->w = r.w;
    out_top->h = top_h;
  }
  if (out_bottom) {
    float by = r.y + top_h + gap;
    float bh = r.h - top_h - gap;
    if (bh < 0.0f)
      bh = 0.0f;
    out_bottom->x = r.x;
    out_bottom->y = by;
    out_bottom->w = r.w;
    out_bottom->h = bh;
  }
}

int32_t tiven_hit_test(tiven_rect_f r, const tiven_input *in, int32_t *out_hovered) {
  int32_t hov = in ? tiven_rect_contains(r, in->mouse_x, in->mouse_y) : 0;
  if (out_hovered) {
    *out_hovered = hov;
  }
  return (hov && in && in->clicked) ? 1 : 0;
}

int32_t tiven_button(tiven_ctx *ctx, tiven_rect_f r, const char *label, int32_t primary,
                     const tiven_input *in) {
  int32_t hovered = 0;
  int32_t clicked = tiven_hit_test(r, in, &hovered);
  if (!ctx) {
    return clicked;
  }
  int32_t down = hovered && in && in->mouse_down;

  /* Graphite & Amber palette tokens (matching docs/DESIGN.md). */
  uint32_t bg = primary ? 0xFFE59A38u : 0xFF1E2126u;
  uint32_t bd = primary ? 0xFFE59A38u : 0xFF2B2F36u;
  uint32_t fg = primary ? 0xFF111214u : 0xFFF2F3F5u;
  if (down) {
    bg = primary ? 0xFFC98124u : 0xFF141619u;
    bd = primary ? 0xFFC98124u : 0xFF363B44u;
  } else if (hovered) {
    bg = primary ? 0xFFF0AE52u : 0xFF262A30u;
    bd = primary ? 0xFFF0AE52u : 0xFF3B4048u;
  }

  tiven_rect(ctx, r.x, r.y, r.w, r.h, bg, bg, bd, 6.0f, 1.0f);
  if (label && label[0] != '\0') {
    int32_t len = (int32_t)strlen(label);
    float tw = 0.0f;
    float th = 0.0f;
    tiven_measure_text(label, len, TIVEN_FONT_BOLD, 13, &tw, &th);
    float tx = r.x + (r.w - tw) * 0.5f;
    float ty = r.y + (r.h - th) * 0.5f;
    tiven_text(ctx, tx, ty, TIVEN_FONT_BOLD, 13, fg, label, len);
  }
  return clicked;
}
