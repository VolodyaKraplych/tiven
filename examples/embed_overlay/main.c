#include "tiven.h"

#include <math.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#define OV_W 640
#define OV_H 360

typedef struct vec3 {
  float x, y, z;
} vec3;

static void draw_pixel(uint32_t *fb, int x, int y, uint32_t color) {
  if (x >= 0 && x < OV_W && y >= 0 && y < OV_H) {
    fb[y * OV_W + x] = color;
  }
}

static void draw_line_3d(uint32_t *fb, int x0, int y0, int x1, int y1, uint32_t color) {
  int dx = abs(x1 - x0);
  int dy = abs(y1 - y0);
  int sx = x0 < x1 ? 1 : -1;
  int sy = y0 < y1 ? 1 : -1;
  int err = dx - dy;
  for (;;) {
    draw_pixel(fb, x0, y0, color);
    if (x0 == x1 && y0 == y1)
      break;
    int e2 = err * 2;
    if (e2 > -dy) {
      err -= dy;
      x0 += sx;
    }
    if (e2 < dx) {
      err += dx;
      y0 += sy;
    }
  }
}

/* Render a rotating 3D wireframe cube into a simulated engine framebuffer. */
static void render_scene_3d(uint32_t *fb, float angle) {
  for (int y = 0; y < OV_H; y++) {
    uint32_t g = (uint32_t)(16 + (y * 12) / OV_H);
    uint32_t b = (uint32_t)(22 + (y * 20) / OV_H);
    uint32_t row = 0xFF000000u | (14u << 16) | (g << 8) | b;
    for (int x = 0; x < OV_W; x++) {
      fb[y * OV_W + x] = row;
    }
  }

  static const vec3 verts[8] = {
      {-1, -1, -1}, {1, -1, -1}, {1, 1, -1}, {-1, 1, -1},
      {-1, -1, 1},  {1, -1, 1},  {1, 1, 1},  {-1, 1, 1},
  };
  static const int edges[12][2] = {
      {0, 1}, {1, 2}, {2, 3}, {3, 0}, {4, 5}, {5, 6},
      {6, 7}, {7, 4}, {0, 4}, {1, 5}, {2, 6}, {3, 7},
  };

  float ca = cosf(angle), sa = sinf(angle);
  float cb = cosf(angle * 0.6f), sb = sinf(angle * 0.6f);
  int px[8], py[8];
  for (int i = 0; i < 8; i++) {
    float x = verts[i].x;
    float y = verts[i].y;
    float z = verts[i].z;
    float rx = x * ca - z * sa;
    float rz = x * sa + z * ca;
    float ry = y * cb - rz * sb;
    float fz = y * sb + rz * cb + 4.2f;
    float proj = 260.0f / fz;
    px[i] = (int)(OV_W * 0.36f + rx * proj);
    py[i] = (int)(OV_H * 0.52f + ry * proj);
  }
  for (int i = 0; i < 12; i++) {
    draw_line_3d(fb, px[edges[i][0]], py[edges[i][0]], px[edges[i][1]], py[edges[i][1]],
                 0xFF6BA6D6u);
  }
}

static void composite_overlay(uint32_t *scene, const uint32_t *ui_px, int stride_px) {
  for (int y = 0; y < OV_H; y++) {
    for (int x = 0; x < OV_W; x++) {
      uint32_t sp = ui_px[y * stride_px + x];
      uint32_t a = (sp >> 24) & 0xFFu;
      if (a == 0u)
        continue;
      if (a == 255u) {
        scene[y * OV_W + x] = sp;
        continue;
      }
      uint32_t dp = scene[y * OV_W + x];
      uint32_t ia = 255u - a;
      uint32_t r = (((sp >> 16) & 0xFFu) * a + ((dp >> 16) & 0xFFu) * ia) / 255u;
      uint32_t g = (((sp >> 8) & 0xFFu) * a + ((dp >> 8) & 0xFFu) * ia) / 255u;
      uint32_t b = ((sp & 0xFFu) * a + (dp & 0xFFu) * ia) / 255u;
      scene[y * OV_W + x] = 0xFF000000u | (r << 16) | (g << 8) | b;
    }
  }
}

static int write_ppm(const char *path, const uint32_t *fb) {
  FILE *f = fopen(path, "wb");
  if (!f)
    return -1;
  fprintf(f, "P6\n%d %d\n255\n", OV_W, OV_H);
  for (int i = 0; i < OV_W * OV_H; i++) {
    uint8_t rgb[3] = {
        (uint8_t)((fb[i] >> 16) & 0xFFu),
        (uint8_t)((fb[i] >> 8) & 0xFFu),
        (uint8_t)(fb[i] & 0xFFu),
    };
    fwrite(rgb, 1, 3, f);
  }
  fclose(f);
  return 0;
}

static void build_hud(tiven_ctx *ctx, const tiven_input *in, int *wireframe_on, int32_t *clicks) {
  tiven_rect_f panel = {412.0f, 20.0f, 208.0f, 196.0f};
  tiven_rect_f inner = tiven_rect_inset(panel, 14.0f);
  tiven_rect_f hdr, body, btn1, rest, btn2;

  tiven_rect_split_v(inner, 28.0f, 10.0f, &hdr, &body);
  tiven_rect_split_v(body, 32.0f, 8.0f, &btn1, &rest);
  tiven_rect_split_v(rest, 32.0f, 8.0f, &btn2, NULL);

  tiven_begin_frame(ctx);
  tiven_shadow(ctx, panel.x, panel.y + 4.0f, panel.w, panel.h, 10.0f, 14.0f, 0x66000000u);
  tiven_glass(ctx, panel.x, panel.y, panel.w, panel.h, 0xD8181A1Du, 0x18FFFFFFu, 0xFF363B44u, 10.0f,
              1.0f);
  tiven_text(ctx, hdr.x, hdr.y + 4.0f, TIVEN_FONT_BOLD, 14, 0xFFF2F3F5u, "Scene Overlay HUD", -1);

  if (tiven_button(ctx, btn1, *wireframe_on ? "Wireframe: ON" : "Wireframe: OFF", 1, in)) {
    *wireframe_on = !*wireframe_on;
    (*clicks)++;
  }
  if (tiven_button(ctx, btn2, "Reset Camera", 0, in)) {
    (*clicks)++;
  }

  char stats[64];
  snprintf(stats, sizeof(stats), "Clicks: %d | 3D + UI", (int)*clicks);
  tiven_text(ctx, inner.x, panel.y + panel.h - 30.0f, TIVEN_FONT_MONO, 11, 0xFF8A919Cu, stats, -1);
  tiven_end_frame(ctx);
}

int main(int argc, char **argv) {
  const char *out_path = NULL;
  for (int i = 1; i + 1 < argc; i++) {
    if (strcmp(argv[i], "--out") == 0) {
      out_path = argv[i + 1];
    }
  }

  uint32_t *scene = (uint32_t *)malloc((size_t)OV_W * OV_H * 4u);
  uint32_t *before = (uint32_t *)malloc((size_t)OV_W * OV_H * 4u);
  if (!scene || !before) {
    free(scene);
    free(before);
    return 1;
  }

  tiven_init();
  tiven_ctx *ctx = tiven_create(OV_W, OV_H, 2, 1.0f);
  if (!ctx) {
    tiven_shutdown();
    free(scene);
    free(before);
    return 1;
  }

  int wireframe_on = 1;
  int32_t clicks = 0;

  /* Frame 1: idle HUD rendered over 3D cube. */
  render_scene_3d(scene, 0.55f);
  memcpy(before, scene, (size_t)OV_W * OV_H * 4u);
  tiven_input idle = {0};
  build_hud(ctx, &idle, &wireframe_on, &clicks);

  tiven_cmd_list list = tiven_get_cmds(ctx);
  if (list.cmd_count < 4 || sizeof(tiven_draw_cmd) != 40) {
    fprintf(stderr, "Mode 1 check failed: cmd_count=%d sizeof=%zu\n", list.cmd_count,
            sizeof(tiven_draw_cmd));
    tiven_destroy(ctx);
    tiven_shutdown();
    free(scene);
    free(before);
    return 1;
  }

  /* Frame 2: simulated click on the primary toggle button inside the overlay. */
  tiven_input click_in = {460.0f, 82.0f, 1, 1, 0, 0, 0, 0};
  build_hud(ctx, &click_in, &wireframe_on, &clicks);
  if (wireframe_on != 0 || clicks != 1) {
    fprintf(stderr, "Hit-test toggle failed: wireframe=%d clicks=%d\n", wireframe_on, (int)clicks);
    tiven_destroy(ctx);
    tiven_shutdown();
    free(scene);
    free(before);
    return 1;
  }

  int32_t rw = 0, rh = 0, stride = 0;
  tiven_frame_stats st = {0};
  const uint32_t *ui_px = tiven_render_rgba(ctx, &rw, &rh, &stride, &st);
  if (!ui_px || rw != OV_W || rh != OV_H) {
    fprintf(stderr, "Mode 2 render failed\n");
    tiven_destroy(ctx);
    tiven_shutdown();
    free(scene);
    free(before);
    return 1;
  }

  composite_overlay(scene, ui_px, stride);
  int changed = 0;
  for (int i = 0; i < OV_W * OV_H; i++) {
    if (scene[i] != before[i])
      changed++;
  }
  if (changed < 1000) {
    fprintf(stderr, "Overlay composite changed too few pixels: %d\n", changed);
    tiven_destroy(ctx);
    tiven_shutdown();
    free(scene);
    free(before);
    return 1;
  }

  printf("Overlay Mode 1 OK: cmd_count=%d sizeof(tiven_draw_cmd)=%zu\n", list.cmd_count,
         sizeof(tiven_draw_cmd));
  printf("Overlay Mode 2 OK: %dx%d composited_px=%d toggle_clicks=%d render_ms=%.3f\n", rw, rh,
         changed, (int)clicks, st.render_ms);

  if (out_path && write_ppm(out_path, scene) == 0) {
    printf("Saved overlay frame: %s\n", out_path);
  }

  tiven_destroy(ctx);
  tiven_shutdown();
  free(scene);
  free(before);
  return 0;
}
