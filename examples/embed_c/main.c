#include "../../include/tiven.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static int count_distinct_colors(const uint32_t *pixels, int32_t w, int32_t h, int32_t stride_px) {
  /* Simple fixed-size open-addressed hash table for RGB sample verification. */
  enum { CAP = 4096 };
  uint32_t seen[CAP];
  uint8_t used[CAP];
  memset(used, 0, sizeof(used));
  int distinct = 0;

  for (int32_t y = 0; y < h; y += 2) {
    const uint32_t *row = pixels + (size_t)y * (size_t)stride_px;
    for (int32_t x = 0; x < w; x += 2) {
      uint32_t rgb = row[x] & 0x00FFFFFFu;
      uint32_t idx = (rgb * 2654435761u) & (CAP - 1u);
      for (int probe = 0; probe < 32; probe++) {
        uint32_t slot = (idx + (uint32_t)probe) & (CAP - 1u);
        if (!used[slot]) {
          used[slot] = 1;
          seen[slot] = rgb;
          distinct++;
          break;
        }
        if (seen[slot] == rgb) {
          break;
        }
      }
    }
  }
  return distinct;
}

int main(int argc, char **argv) {
  const char *out_path = NULL;
  for (int i = 1; i + 1 < argc; i++) {
    if (strcmp(argv[i], "--out") == 0) {
      out_path = argv[i + 1];
    }
  }

  const int32_t W = 480;
  const int32_t H = 270;

  tiven_init();
  tiven_ctx *ctx = tiven_create(W, H, 2, 1.0f);
  if (!ctx) {
    fprintf(stderr, "ERROR: tiven_create failed\n");
    tiven_shutdown();
    return 1;
  }

  /* Record a frame (zero per-frame mallocs after warmup). */
  tiven_begin_frame(ctx);
  tiven_rect(ctx, 0, 0, (float)W, (float)H, 0xFF0C101Au, 0xFF080B12u, 0u, 0.0f, 0.0f);
  tiven_rect(ctx, 20, 20, 440, 230, 0xFF131926u, 0xFF0F1420u, 0xFF243047u, 12.0f, 1.0f);
  tiven_shadow(ctx, 56, 62, 368, 126, 12.0f, 16.0f, 0x58000000u);
  tiven_glass(ctx, 56, 56, 368, 126, 0x991E293Bu, 0x26FFFFFFu, 0xFF38BDF8u, 12.0f, 1.2f);
  tiven_line(ctx, 76, 152, 404, 152, 2.0f, 0xFF34D399u);
  tiven_text(ctx, 76, 78, TIVEN_FONT_BOLD, 18, 0xFFF8FAFCu, "tiven C ABI (Привіт!)", -1);
  tiven_end_frame(ctx);

  /* Mode 1: flat command buffer inspection (for custom Vulkan/OpenGL/DX12 engines). */
  tiven_cmd_list list = tiven_get_cmds(ctx);
  if (!list.cmds || list.cmd_count != 6 || list.text_len <= 0) {
    fprintf(stderr, "ERROR: Mode 1 failed: cmds=%p count=%d text_len=%d\n", (const void *)list.cmds,
            list.cmd_count, list.text_len);
    tiven_destroy(ctx);
    tiven_shutdown();
    return 1;
  }
  if (list.cmds[0].kind != TIVEN_CMD_RECT || list.cmds[2].kind != TIVEN_CMD_SHADOW ||
      list.cmds[3].kind != TIVEN_CMD_GLASS || list.cmds[4].kind != TIVEN_CMD_LINE ||
      list.cmds[5].kind != TIVEN_CMD_TEXT) {
    fprintf(stderr, "ERROR: Mode 1 unexpected command kinds\n");
    tiven_destroy(ctx);
    tiven_shutdown();
    return 1;
  }
  printf("Mode 1 OK: cmd_count=%d text_len=%d sizeof(tiven_draw_cmd)=%zu\n", list.cmd_count,
         list.text_len, sizeof(tiven_draw_cmd));

  /* Mode 2: offscreen CPU SIMD pixel buffer (for Raylib UpdateTexture / GL / Vulkan upload). */
  int32_t out_w = 0, out_h = 0, stride_px = 0;
  tiven_frame_stats stats;
  memset(&stats, 0, sizeof(stats));
  const uint32_t *pixels = tiven_render_rgba(ctx, &out_w, &out_h, &stride_px, &stats);
  if (!pixels || out_w != W || out_h != H || stride_px < W) {
    fprintf(stderr, "ERROR: Mode 2 failed: pixels=%p size=%dx%d stride=%d\n", (const void *)pixels,
            out_w, out_h, stride_px);
    tiven_destroy(ctx);
    tiven_shutdown();
    return 1;
  }
  int distinct = count_distinct_colors(pixels, out_w, out_h, stride_px);
  if (distinct < 5) {
    fprintf(stderr, "ERROR: Mode 2 image looks blank (distinct=%d)\n", distinct);
    tiven_destroy(ctx);
    tiven_shutdown();
    return 1;
  }
  printf("Mode 2 OK: %dx%d stride=%d distinct_rgb=%d dirty_tiles=%d/%d render_ms=%.3f\n", out_w,
         out_h, stride_px, distinct, stats.dirty_tiles, stats.total_tiles, stats.render_ms);

  if (out_path && tiven_save_ppm(ctx, out_path) != 0) {
    fprintf(stderr, "ERROR: tiven_save_ppm(%s) failed\n", out_path);
    tiven_destroy(ctx);
    tiven_shutdown();
    return 1;
  }
  if (out_path) {
    printf("Saved snapshot: %s\n", out_path);
  }

  tiven_destroy(ctx);
  tiven_shutdown();
  return 0;
}
