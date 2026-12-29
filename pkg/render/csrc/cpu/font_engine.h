#ifndef FONT_ENGINE_H
#define FONT_ENGINE_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

#define FONT_ATLAS_W 1024
#define FONT_ATLAS_H 1024
#define FONT_MAX_SHAPED_GLYPHS 256
#define FONT_SDF_REF_PX 36
#define FONT_SDF_SPREAD 5

typedef struct {
  uint16_t ax, ay;   /* position in R8 atlas */
  uint16_t bw, bh;   /* bitmap width & height in px */
  int16_t left, top; /* bitmap_left, bitmap_top relative to baseline */
  int16_t adv_x;     /* fallback advance in px */
} CachedGlyph;

typedef struct {
  uint32_t glyph_id;
  int16_t x_off;
  int16_t y_off;
  int16_t x_adv;
  CachedGlyph g;
} ShapedGlyph;

typedef struct {
  int count;
  float width;
  float height;
  float ascent;
  uint64_t hash;
  uint8_t monotonic;
  const ShapedGlyph *glyphs;
} ShapedRun;

/* Internal C API used by renderer_cpu.c, backend_wayland.c (EGL), and backend_android.c */
int font_engine_is_active(void);
const uint8_t *font_atlas_pixels(int *out_w, int *out_h);
uint32_t font_atlas_version(void);
uint32_t font_atlas_reset_gen(void);
void font_begin_frame(void);
void font_atlas_dirty_rows(int *out_y0, int *out_y1);
void font_shape_batch_begin(void);
const ShapedRun *font_shape_text_locked(const uint8_t *utf8, int len, int font_id, int px_size);
void font_shape_batch_end(void);

/*
 * Shape UTF-8 text and ensure all glyphs are rasterized in the shared R8 atlas.
 * MUST be called on the main/render thread before CPU worker threads read the atlas.
 * Returns pointer to an immutable cached ShapedRun valid until next frame.
 */
const ShapedRun *font_shape_text(const uint8_t *utf8, int len, int font_id, int px_size);
const ShapedRun *font_shape_text_sdf(const uint8_t *utf8, int len, int font_id);

#ifdef __cplusplus
}
#endif

#endif /* FONT_ENGINE_H */
