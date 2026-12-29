/* Windows GDI TrueType font engine (GetGlyphOutlineW). */
#ifdef _WIN32
#define UNICODE
#define _UNICODE
#include <windows.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "../common/ui_common.h"
#include "../cpu/font_engine.h"

#define WIN_GLYPH_CACHE_CAP 4096
#define WIN_RUN_CACHE_CAP 1024
#define WIN_HFONT_CACHE_CAP 64

typedef struct {
  uint64_t key;
  CachedGlyph g;
  int used;
} WinGlyphEntry;

typedef struct {
  uint64_t hash;
  int len;
  int font_id;
  int px_size;
  ShapedGlyph glyph_buf[FONT_MAX_SHAPED_GLYPHS];
  ShapedRun run;
  int used;
} WinRunEntry;

typedef struct {
  int font_id;
  int px_size;
  HFONT hfont;
  float ascent;
  float height;
} WinHFontEntry;

static struct {
  int inited;
  int active;
  HDC hdc;
  uint8_t *atlas;
  int atlas_x;
  int atlas_y;
  int row_h;
  uint32_t atlas_ver;
  int dirty_y0;
  int dirty_y1;
  WinGlyphEntry glyphs[WIN_GLYPH_CACHE_CAP];
  WinRunEntry runs[WIN_RUN_CACHE_CAP];
  WinHFontEntry hfonts[WIN_HFONT_CACHE_CAP];
  int hfont_count;
  uint8_t scratch[16384];
  char info[128];
} g_wfe;

static inline uint32_t decode_utf8(const uint8_t *s, int len, int *idx) {
  if (*idx >= len)
    return 0;
  uint8_t c = s[*idx];
  if (c < 0x80) {
    (*idx)++;
    return c;
  }
  if ((c & 0xE0) == 0xC0 && *idx + 1 < len) {
    uint32_t cp = ((uint32_t)(c & 0x1F) << 6) | (uint32_t)(s[*idx + 1] & 0x3F);
    *idx += 2;
    return cp;
  }
  if ((c & 0xF0) == 0xE0 && *idx + 2 < len) {
    uint32_t cp = ((uint32_t)(c & 0x0F) << 12) | ((uint32_t)(s[*idx + 1] & 0x3F) << 6) |
                  (uint32_t)(s[*idx + 2] & 0x3F);
    *idx += 3;
    return cp;
  }
  if ((c & 0xF8) == 0xF0 && *idx + 3 < len) {
    uint32_t cp = ((uint32_t)(c & 0x07) << 18) | ((uint32_t)(s[*idx + 1] & 0x3F) << 12) |
                  ((uint32_t)(s[*idx + 2] & 0x3F) << 6) | (uint32_t)(s[*idx + 3] & 0x3F);
    *idx += 4;
    return cp;
  }
  (*idx)++;
  return '?';
}

static uint64_t hash_run_key(const uint8_t *utf8, int len, int font_id, int px_size) {
  uint64_t h = 14695981039346656037ULL;
  h ^= (uint64_t)(uint32_t)font_id;
  h *= 1099511628211ULL;
  h ^= (uint64_t)(uint32_t)px_size;
  h *= 1099511628211ULL;
  for (int i = 0; i < len; i++) {
    h ^= (uint64_t)utf8[i];
    h *= 1099511628211ULL;
  }
  return h ? h : 1;
}

static WinHFontEntry *get_hfont(int font_id, int px_size) {
  if (px_size < 8)
    px_size = 8;
  if (px_size > 96)
    px_size = 96;
  for (int i = 0; i < g_wfe.hfont_count; i++) {
    if (g_wfe.hfonts[i].font_id == font_id && g_wfe.hfonts[i].px_size == px_size) {
      return &g_wfe.hfonts[i];
    }
  }
  int slot = g_wfe.hfont_count;
  if (slot >= WIN_HFONT_CACHE_CAP) {
    slot = WIN_HFONT_CACHE_CAP - 1;
    if (g_wfe.hfonts[slot].hfont)
      DeleteObject(g_wfe.hfonts[slot].hfont);
  } else {
    g_wfe.hfont_count++;
  }
  const wchar_t *face = L"Segoe UI";
  int weight = FW_NORMAL;
  if (font_id == UI_FONT_BOLD) {
    face = L"Segoe UI";
    weight = FW_SEMIBOLD;
  } else if (font_id == UI_FONT_MONO) {
    face = L"Consolas";
    weight = FW_NORMAL;
  }
  HFONT hf =
      CreateFontW(-px_size, 0, 0, 0, weight, FALSE, FALSE, FALSE, DEFAULT_CHARSET, OUT_TT_PRECIS,
                  CLIP_DEFAULT_PRECIS, ANTIALIASED_QUALITY, DEFAULT_PITCH | FF_DONTCARE, face);
  WinHFontEntry *e = &g_wfe.hfonts[slot];
  e->font_id = font_id;
  e->px_size = px_size;
  e->hfont = hf;
  e->ascent = (float)px_size * 0.80f;
  e->height = (float)px_size * 1.25f;
  if (hf && g_wfe.hdc) {
    HGDIOBJ old = SelectObject(g_wfe.hdc, hf);
    TEXTMETRICW tm;
    if (GetTextMetricsW(g_wfe.hdc, &tm)) {
      e->ascent = (float)tm.tmAscent;
      e->height = (float)tm.tmHeight;
    }
    SelectObject(g_wfe.hdc, old);
  }
  return e;
}

static void atlas_reset(void) {
  memset(g_wfe.atlas, 0, (size_t)FONT_ATLAS_W * FONT_ATLAS_H);
  memset(g_wfe.glyphs, 0, sizeof(g_wfe.glyphs));
  memset(g_wfe.runs, 0, sizeof(g_wfe.runs));
  g_wfe.atlas_x = 2;
  g_wfe.atlas_y = 2;
  g_wfe.row_h = 0;
  g_wfe.atlas_ver++;
  g_wfe.dirty_y0 = 0;
  g_wfe.dirty_y1 = FONT_ATLAS_H;
}

static CachedGlyph rasterize_glyph(uint32_t cp, int font_id, int px_size, WinHFontEntry *fe) {
  uint64_t key = ((uint64_t)(uint32_t)(font_id & 0xF) << 56) |
                 ((uint64_t)(uint32_t)(px_size & 0xFF) << 48) | (uint64_t)cp;
  uint32_t idx = (uint32_t)((key ^ (key >> 17) ^ (key >> 33)) & (WIN_GLYPH_CACHE_CAP - 1));
  for (int probe = 0; probe < 16; probe++) {
    WinGlyphEntry *e = &g_wfe.glyphs[(idx + probe) & (WIN_GLYPH_CACHE_CAP - 1)];
    if (e->used && e->key == key)
      return e->g;
    if (!e->used) {
      idx = (idx + probe) & (WIN_GLYPH_CACHE_CAP - 1);
      break;
    }
  }

  CachedGlyph g;
  memset(&g, 0, sizeof(g));
  if (!g_wfe.hdc || !fe || !fe->hfont)
    return g;

  SelectObject(g_wfe.hdc, fe->hfont);
  MAT2 mat;
  memset(&mat, 0, sizeof(mat));
  mat.eM11.value = 1;
  mat.eM22.value = 1;

  UINT ucp = (cp <= 0xFFFF) ? (UINT)cp : (UINT)'?';
  GLYPHMETRICS gm;
  memset(&gm, 0, sizeof(gm));
  DWORD need = GetGlyphOutlineW(g_wfe.hdc, ucp, GGO_GRAY8_BITMAP, &gm, 0, NULL, &mat);
  if (need == GDI_ERROR) {
    /* Fallback for space or unsupported control char */
    ABC abc;
    if (GetCharABCWidthsW(g_wfe.hdc, ucp, ucp, &abc)) {
      g.adv_x = (int16_t)(abc.abcA + (int)abc.abcB + abc.abcC);
    } else {
      g.adv_x = (int16_t)(px_size / 2);
    }
  } else {
    g.adv_x = (int16_t)gm.gmCellIncX;
    int bw = (int)gm.gmBlackBoxX;
    int bh = (int)gm.gmBlackBoxY;
    g.left = (int16_t)gm.gmptGlyphOrigin.x;
    g.top = (int16_t)gm.gmptGlyphOrigin.y;
    if (need > 0 && bw > 0 && bh > 0 && need <= sizeof(g_wfe.scratch)) {
      DWORD got =
          GetGlyphOutlineW(g_wfe.hdc, ucp, GGO_GRAY8_BITMAP, &gm, need, g_wfe.scratch, &mat);
      if (got != GDI_ERROR) {
        if (g_wfe.atlas_x + bw + 2 >= FONT_ATLAS_W) {
          g_wfe.atlas_x = 2;
          g_wfe.atlas_y += g_wfe.row_h + 2;
          g_wfe.row_h = 0;
        }
        if (g_wfe.atlas_y + bh + 2 >= FONT_ATLAS_H) {
          atlas_reset();
        }
        int ax = g_wfe.atlas_x;
        int ay = g_wfe.atlas_y;
        int pitch = (bw + 3) & ~3;
        for (int y = 0; y < bh; y++) {
          const uint8_t *src = g_wfe.scratch + (size_t)y * (size_t)pitch;
          uint8_t *dst = g_wfe.atlas + (size_t)(ay + y) * FONT_ATLAS_W + ax;
          for (int x = 0; x < bw; x++) {
            unsigned v = src[x];
            /* GGO_GRAY8_BITMAP produces values 0..64 */
            unsigned a = (v >= 64) ? 255u : (v * 255u + 32u) / 64u;
            dst[x] = (uint8_t)a;
          }
        }
        g.ax = (uint16_t)ax;
        g.ay = (uint16_t)ay;
        g.bw = (uint16_t)bw;
        g.bh = (uint16_t)bh;
        g_wfe.atlas_x += bw + 2;
        if (bh > g_wfe.row_h)
          g_wfe.row_h = bh;
        g_wfe.atlas_ver++;
        if (ay < g_wfe.dirty_y0)
          g_wfe.dirty_y0 = ay;
        if (ay + bh > g_wfe.dirty_y1)
          g_wfe.dirty_y1 = ay + bh;
      }
    }
  }

  WinGlyphEntry *slot = &g_wfe.glyphs[idx];
  slot->key = key;
  slot->g = g;
  slot->used = 1;
  return g;
}

void ui_font_init(void) {
  if (g_wfe.inited)
    return;
  g_wfe.inited = 1;
  g_wfe.atlas = (uint8_t *)calloc((size_t)FONT_ATLAS_W * FONT_ATLAS_H, 1);
  g_wfe.hdc = CreateCompatibleDC(NULL);
  g_wfe.atlas_x = 2;
  g_wfe.atlas_y = 2;
  g_wfe.dirty_y0 = FONT_ATLAS_H;
  g_wfe.dirty_y1 = 0;
  if (g_wfe.atlas && g_wfe.hdc) {
    g_wfe.active = 1;
    snprintf(g_wfe.info, sizeof(g_wfe.info), "Win32 GDI TrueType (Segoe UI / Consolas, cached)");
  } else {
    g_wfe.active = 0;
    snprintf(g_wfe.info, sizeof(g_wfe.info), "Bitmap 8x8 fallback");
  }
}

void ui_font_shutdown(void) {
  if (!g_wfe.inited)
    return;
  for (int i = 0; i < g_wfe.hfont_count; i++) {
    if (g_wfe.hfonts[i].hfont)
      DeleteObject(g_wfe.hfonts[i].hfont);
  }
  if (g_wfe.hdc)
    DeleteDC(g_wfe.hdc);
  free(g_wfe.atlas);
  memset(&g_wfe, 0, sizeof(g_wfe));
}

const char *ui_font_info(void) {
  if (!g_wfe.inited)
    ui_font_init();
  return g_wfe.info;
}

int font_engine_is_active(void) {
  if (!g_wfe.inited)
    ui_font_init();
  return g_wfe.active;
}

const uint8_t *font_atlas_pixels(int *out_w, int *out_h) {
  if (out_w)
    *out_w = FONT_ATLAS_W;
  if (out_h)
    *out_h = FONT_ATLAS_H;
  return g_wfe.atlas;
}

uint32_t font_atlas_version(void) { return g_wfe.atlas_ver; }
uint32_t font_atlas_reset_gen(void) { return 0; }
void font_begin_frame(void) {}
void font_shape_batch_begin(void) {}
void font_shape_batch_end(void) {}

void font_atlas_dirty_rows(int *out_y0, int *out_y1) {
  if (out_y0)
    *out_y0 = g_wfe.dirty_y0;
  if (out_y1)
    *out_y1 = g_wfe.dirty_y1;
  g_wfe.dirty_y0 = FONT_ATLAS_H;
  g_wfe.dirty_y1 = 0;
}

const ShapedRun *font_shape_text(const uint8_t *utf8, int len, int font_id, int px_size) {
  if (!g_wfe.inited)
    ui_font_init();
  if (!g_wfe.active || !utf8 || len <= 0)
    return NULL;
  if (px_size < 8)
    px_size = 8;

  uint64_t h = hash_run_key(utf8, len, font_id, px_size);
  uint32_t slot = (uint32_t)(h & (WIN_RUN_CACHE_CAP - 1));
  WinRunEntry *e = &g_wfe.runs[slot];
  if (e->used && e->hash == h && e->len == len && e->font_id == font_id && e->px_size == px_size) {
    return &e->run;
  }

  WinHFontEntry *fe = get_hfont(font_id, px_size);
  ShapedRun *r = &e->run;
  r->count = 0;
  r->width = 0.0f;
  r->height = fe->height;
  r->ascent = fe->ascent;
  r->hash = h;
  r->monotonic = 1;
  r->glyphs = e->glyph_buf;

  int i = 0;
  while (i < len && r->count < FONT_MAX_SHAPED_GLYPHS) {
    uint32_t cp = decode_utf8(utf8, len, &i);
    if (cp == '\n' || cp == '\r')
      continue;
    CachedGlyph g = rasterize_glyph(cp, font_id, px_size, fe);
    ShapedGlyph *sg = &e->glyph_buf[r->count++];
    sg->glyph_id = cp;
    sg->x_off = 0;
    sg->y_off = 0;
    sg->x_adv = g.adv_x;
    sg->g = g;
    r->width += (float)g.adv_x;
  }
  e->hash = h;
  e->len = len;
  e->font_id = font_id;
  e->px_size = px_size;
  e->used = 1;
  return r;
}

const ShapedRun *font_shape_text_locked(const uint8_t *utf8, int len, int font_id, int px_size) {
  return font_shape_text(utf8, len, font_id, px_size);
}

const ShapedRun *font_shape_text_sdf(const uint8_t *utf8, int len, int font_id) {
  return font_shape_text(utf8, len, font_id, FONT_SDF_REF_PX);
}

void ui_measure_text(const char *utf8, int len, int font_id, int px_size, float *out_w,
                     float *out_h) {
  if (!g_wfe.inited)
    ui_font_init();
  if (!utf8 || len <= 0) {
    if (out_w)
      *out_w = 0.0f;
    if (out_h)
      *out_h = (float)(px_size > 0 ? px_size : 14);
    return;
  }
  const ShapedRun *r = font_shape_text((const uint8_t *)utf8, len, font_id, px_size);
  if (r) {
    if (out_w)
      *out_w = r->width;
    if (out_h)
      *out_h = r->height;
    return;
  }
  if (out_w)
    *out_w = (float)len * (float)px_size * 0.55f;
  if (out_h)
    *out_h = (float)px_size * 1.2f;
}
#endif /* _WIN32 */
