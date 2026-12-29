#ifndef _WIN32
#define _GNU_SOURCE
#include "../common/ui_common.h"
#include "font_engine.h"
#include "font_embedded_r8.h"

#include <ctype.h>
#include <dlfcn.h>
#include <math.h>
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>
#include <unistd.h>

static pthread_mutex_t g_font_mu = PTHREAD_MUTEX_INITIALIZER;
#define FONT_LOCK() pthread_mutex_lock(&g_font_mu)
#define FONT_UNLOCK() pthread_mutex_unlock(&g_font_mu)

/* Minimal ABI-exact FreeType 2, HarfBuzz, and Fontconfig types (via dlopen) */
typedef signed long FT_Long;
typedef signed long FT_Pos;
typedef signed long FT_Fixed;
typedef int FT_Int;
typedef unsigned int FT_UInt;
typedef short FT_Short;
typedef unsigned short FT_UShort;
typedef char FT_String;

typedef struct {
  FT_Pos x, y;
} FT_Vector;
typedef struct {
  FT_Pos xMin, yMin, xMax, yMax;
} FT_BBox;
typedef struct {
  void *data;
  void (*finalizer)(void *);
} FT_Generic;

typedef struct {
  unsigned int rows;
  unsigned int width;
  int pitch;
  unsigned char *buffer;
  unsigned short num_grays;
  unsigned char pixel_mode;
  unsigned char palette_mode;
  void *palette;
} FT_Bitmap;

typedef struct {
  FT_Pos width, height;
  FT_Pos horiBearingX, horiBearingY, horiAdvance;
  FT_Pos vertBearingX, vertBearingY, vertAdvance;
} FT_Glyph_Metrics;

typedef struct {
  void *library;
  void *face;
  void *next;
  FT_UInt glyph_index;
  FT_Generic generic;
  FT_Glyph_Metrics metrics;
  FT_Fixed linearHoriAdvance;
  FT_Fixed linearVertAdvance;
  FT_Vector advance;
  unsigned int format;
  FT_Bitmap bitmap;
  FT_Int bitmap_left;
  FT_Int bitmap_top;
} FT_GlyphSlotRec;

typedef struct {
  FT_Long num_faces;
  FT_Long face_index;
  FT_Long face_flags;
  FT_Long style_flags;
  FT_Long num_glyphs;
  FT_String *family_name;
  FT_String *style_name;
  FT_Int num_fixed_sizes;
  void *available_sizes;
  FT_Int num_charmaps;
  void *charmaps;
  FT_Generic generic;
  FT_BBox bbox;
  FT_UShort units_per_EM;
  FT_Short ascender;
  FT_Short descender;
  FT_Short height;
  FT_Short max_advance_width;
  FT_Short max_advance_height;
  FT_Short underline_position;
  FT_Short underline_thickness;
  FT_GlyphSlotRec *glyph;
} FT_FaceRec;

#define FT_LOAD_RENDER (1 << 2)
#define FT_LOAD_TARGET_LIGHT (1 << 16)
#define FT_PIXEL_MODE_MONO 1

typedef struct {
  uint32_t codepoint;
  uint32_t mask;
  uint32_t cluster;
  uint32_t var1;
  uint32_t var2;
} hb_glyph_info_t;

typedef struct {
  int32_t x_advance;
  int32_t y_advance;
  int32_t x_offset;
  int32_t y_offset;
  uint32_t var;
} hb_glyph_position_t;

#define GLYPH_CACHE_CAP 4096
#define SHAPE_CACHE_CAP 2048
#define SHAPE_KEY_MAX 256
#define SHAPE_GLYPH_POOL_CAP 32768
#define SHAPE_TEXT_POOL_CAP 131072

typedef struct {
  uint64_t key;
  uint8_t used;
  CachedGlyph g;
} GlyphEntry;

typedef struct {
  uint64_t hash;
  uint32_t last_use;
  uint32_t text_off;
  uint32_t glyph_off;
  int font_id;
  int px_size;
  int len;
  uint8_t used;
  ShapedRun run;
} ShapeEntry;

typedef struct {
  int active;
  int initialized;
  int embedded_mode;
  char info[160];

  void *ft_lib;
  void *hb_lib;
  void *fc_lib;
  void *fc_cfg;
  void *ft_instance;

  int (*FT_Init_FreeType)(void **);
  int (*FT_Done_FreeType)(void *);
  int (*FT_New_Face)(void *, const char *, long, FT_FaceRec **);
  int (*FT_Done_Face)(FT_FaceRec *);
  int (*FT_Set_Pixel_Sizes)(FT_FaceRec *, unsigned int, unsigned int);
  int (*FT_Load_Glyph)(FT_FaceRec *, unsigned int, int);
  unsigned int (*FT_Get_Char_Index)(FT_FaceRec *, unsigned long);

  void *(*hb_ft_font_create_referenced)(FT_FaceRec *);
  void (*hb_ft_font_changed)(void *);
  void (*hb_font_destroy)(void *);
  void *(*hb_buffer_create)(void);
  void (*hb_buffer_destroy)(void *);
  void (*hb_buffer_clear_contents)(void *);
  void (*hb_buffer_add_utf8)(void *, const char *, int, unsigned int, int);
  void (*hb_buffer_guess_segment_properties)(void *);
  void (*hb_shape)(void *, void *, const void *, unsigned int);
  hb_glyph_info_t *(*hb_buffer_get_glyph_infos)(void *, unsigned int *);
  hb_glyph_position_t *(*hb_buffer_get_glyph_positions)(void *, unsigned int *);

  FT_FaceRec *faces[3];
  void *hb_fonts[3];
  int cur_px[3];
  void *hb_buf;

  uint8_t *atlas;
  int shelf_x, shelf_y, shelf_h;
  uint32_t atlas_ver;
  uint32_t atlas_reset_gen;
  int dirty_y0, dirty_y1;

  uint32_t shape_tick;
  uint32_t frame_start_tick;
  ShapedGlyph *shape_glyph_pool;
  uint32_t shape_glyph_used;
  uint8_t *shape_text_pool;
  uint32_t shape_text_used;
  GlyphEntry glyph_cache[GLYPH_CACHE_CAP];
  ShapeEntry shape_cache[SHAPE_CACHE_CAP];
} FontEngine;

static FontEngine g_fe;

static inline uint64_t fnv1a_64(const uint8_t *data, int len, int font_id, int px_size) {
  uint64_t h = 14695981039346656037ull;
  h ^= (uint64_t)font_id;
  h *= 1099511628211ull;
  h ^= (uint64_t)px_size;
  h *= 1099511628211ull;
  for (int i = 0; i < len; i++) {
    h ^= data[i];
    h *= 1099511628211ull;
  }
  return h;
}

/*
 * Fast (<0.1 ms) OS primary UI font family detection from KDE Plasma / GTK3 configs.
 * Avoids loading libfontconfig on startup when the resolved paths are already cached.
 */
static int detect_os_ui_font_family(char *out_fam, size_t out_sz) {
  const char *home = getenv("HOME");
  if (!home || !home[0])
    return 0;

  /* KDE Plasma: ~/.config/kdeglobals -> font=Noto Sans,10,... */
  char path[512];
  snprintf(path, sizeof(path), "%s/.config/kdeglobals", home);
  FILE *f = fopen(path, "r");
  if (f) {
    char line[256];
    int in_general = 0;
    while (fgets(line, sizeof(line), f)) {
      if (line[0] == '[') {
        in_general = (strncmp(line, "[General]", 9) == 0);
        continue;
      }
      if (in_general && strncmp(line, "font=", 5) == 0) {
        char *comma = strchr(line + 5, ',');
        if (comma)
          *comma = '\0';
        char *nl = strpbrk(line + 5, "\r\n");
        if (nl)
          *nl = '\0';
        if (line[5]) {
          snprintf(out_fam, out_sz, "%.*s", (int)(out_sz - 1), line + 5);
          fclose(f);
          return 1;
        }
      }
    }
    fclose(f);
  }

  /* GTK3 / GNOME / Sway: ~/.config/gtk-3.0/settings.ini -> gtk-font-name=Inter 10 */
  snprintf(path, sizeof(path), "%s/.config/gtk-3.0/settings.ini", home);
  f = fopen(path, "r");
  if (f) {
    char line[256];
    while (fgets(line, sizeof(line), f)) {
      if (strncmp(line, "gtk-font-name", 13) == 0) {
        char *eq = strchr(line, '=');
        if (!eq)
          continue;
        eq++;
        while (*eq == ' ' || *eq == '\t')
          eq++;
        char *nl = strpbrk(eq, "\r\n");
        if (nl)
          *nl = '\0';
        /* Strip trailing size number (e.g. "Inter 10" -> "Inter") */
        char *end = eq + strlen(eq);
        while (end > eq && (isdigit((unsigned char)end[-1]) || end[-1] == ' ' || end[-1] == '.'))
          end--;
        *end = '\0';
        if (*eq) {
          snprintf(out_fam, out_sz, "%s", eq);
          fclose(f);
          return 1;
        }
      }
    }
    fclose(f);
  }
  return 0;
}

static void get_font_cache_path(char *out, size_t out_sz) {
  const char *xdg = getenv("XDG_CACHE_HOME");
  const char *home = getenv("HOME");
  if (xdg && xdg[0]) {
    snprintf(out, out_sz, "%s/ui_engine/fonts.cache", xdg);
  } else if (home && home[0]) {
    snprintf(out, out_sz, "%s/.cache/ui_engine/fonts.cache", home);
  } else {
    out[0] = '\0';
  }
}

static int load_cached_font_paths(const char *os_fam, char paths[3][512]) {
  char cpath[512];
  get_font_cache_path(cpath, sizeof(cpath));
  if (!cpath[0])
    return 0;
  FILE *f = fopen(cpath, "r");
  if (!f)
    return 0;

  char saved_fam[128] = {0};
  if (!fgets(saved_fam, sizeof(saved_fam), f)) {
    fclose(f);
    return 0;
  }
  char *nl = strpbrk(saved_fam, "\r\n");
  if (nl)
    *nl = '\0';
  if (strcmp(saved_fam, os_fam ? os_fam : "") != 0) {
    fclose(f);
    return 0; /* OS font preference changed: invalidate cache */
  }

  int ok = 1;
  for (int s = 0; s < 3; s++) {
    if (!fgets(paths[s], 512, f)) {
      ok = 0;
      break;
    }
    nl = strpbrk(paths[s], "\r\n");
    if (nl)
      *nl = '\0';
    if (!paths[s][0] || access(paths[s], R_OK) != 0) {
      ok = 0;
      break;
    }
  }
  fclose(f);
  return ok;
}

static void save_cached_font_paths(const char *os_fam, char paths[3][512]) {
  char cpath[512];
  get_font_cache_path(cpath, sizeof(cpath));
  if (!cpath[0])
    return;
  char dir[512];
  snprintf(dir, sizeof(dir), "%s", cpath);
  char *slash = strrchr(dir, '/');
  if (slash) {
    *slash = '\0';
    char parent[512];
    snprintf(parent, sizeof(parent), "%s", dir);
    char *p2 = strrchr(parent, '/');
    if (p2) {
      *p2 = '\0';
      mkdir(parent, 0755);
    }
    mkdir(dir, 0755);
  }
  FILE *f = fopen(cpath, "w");
  if (!f)
    return;
  fprintf(f, "%s\n%s\n%s\n%s\n", os_fam ? os_fam : "", paths[0], paths[1], paths[2]);
  fclose(f);
}

static int resolve_fontconfig(const char *query, char *out_path, size_t out_sz) {
  if (!g_fe.fc_lib) {
    g_fe.fc_lib = dlopen("libfontconfig.so.1", RTLD_LAZY | RTLD_LOCAL);
  }
  if (!g_fe.fc_lib)
    return 0;
  void *(*FcInitLoadConfigAndFonts)(void) = dlsym(g_fe.fc_lib, "FcInitLoadConfigAndFonts");
  void *(*FcNameParse)(const unsigned char *) = dlsym(g_fe.fc_lib, "FcNameParse");
  int (*FcConfigSubstitute)(void *, void *, int) = dlsym(g_fe.fc_lib, "FcConfigSubstitute");
  void (*FcDefaultSubstitute)(void *) = dlsym(g_fe.fc_lib, "FcDefaultSubstitute");
  void *(*FcFontMatch)(void *, void *, int *) = dlsym(g_fe.fc_lib, "FcFontMatch");
  int (*FcPatternGetString)(const void *, const char *, int, unsigned char **) =
      dlsym(g_fe.fc_lib, "FcPatternGetString");
  void (*FcPatternDestroy)(void *) = dlsym(g_fe.fc_lib, "FcPatternDestroy");
  if (!FcInitLoadConfigAndFonts || !FcNameParse || !FcConfigSubstitute || !FcDefaultSubstitute ||
      !FcFontMatch || !FcPatternGetString || !FcPatternDestroy) {
    return 0;
  }
  if (!g_fe.fc_cfg)
    g_fe.fc_cfg = FcInitLoadConfigAndFonts();
  if (!g_fe.fc_cfg)
    return 0;

  void *pat = FcNameParse((const unsigned char *)query);
  if (!pat)
    return 0;
  FcConfigSubstitute(g_fe.fc_cfg, pat, 0);
  FcDefaultSubstitute(pat);
  int res = 0;
  void *match = FcFontMatch(g_fe.fc_cfg, pat, &res);
  int ok = 0;
  if (match) {
    unsigned char *file = NULL;
    if (FcPatternGetString(match, "file", 0, &file) == 0 && file && file[0]) {
      snprintf(out_path, out_sz, "%s", (const char *)file);
      ok = 1;
    }
    FcPatternDestroy(match);
  }
  FcPatternDestroy(pat);
  return ok;
}

static int find_direct_system_font(int slot, char *out_path, size_t out_sz) {
  static const char *const sans_paths[] = {
      "/system/fonts/Roboto-Regular.ttf",
      "/system/fonts/NotoSans-Regular.ttf",
      "/system/fonts/DroidSans.ttf",
      "/usr/share/fonts/noto/NotoSans-Regular.ttf",
      "/usr/share/fonts/truetype/noto/NotoSans-Regular.ttf",
      "/usr/share/fonts/TTF/DejaVuSans.ttf",
      "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
      "/usr/share/fonts/liberation/LiberationSans-Regular.ttf",
      "/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
      NULL};
  static const char *const bold_paths[] = {
      "/system/fonts/Roboto-Bold.ttf",
      "/system/fonts/NotoSans-Bold.ttf",
      "/system/fonts/Roboto-Medium.ttf",
      "/usr/share/fonts/noto/NotoSans-Bold.ttf",
      "/usr/share/fonts/truetype/noto/NotoSans-Bold.ttf",
      "/usr/share/fonts/TTF/DejaVuSans-Bold.ttf",
      "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf",
      "/usr/share/fonts/liberation/LiberationSans-Bold.ttf",
      "/usr/share/fonts/truetype/liberation/LiberationSans-Bold.ttf",
      NULL};
  static const char *const mono_paths[] = {
      "/system/fonts/DroidSansMono.ttf",
      "/system/fonts/RobotoMono-Regular.ttf",
      "/system/fonts/CutiveMono.ttf",
      "/usr/share/fonts/noto/NotoSansMono-Regular.ttf",
      "/usr/share/fonts/truetype/noto/NotoSansMono-Regular.ttf",
      "/usr/share/fonts/TTF/DejaVuSansMono.ttf",
      "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
      "/usr/share/fonts/liberation/LiberationMono-Regular.ttf",
      NULL};
  const char *const *list = (slot == UI_FONT_BOLD)   ? bold_paths
                            : (slot == UI_FONT_MONO) ? mono_paths
                                                     : sans_paths;
  for (int i = 0; list[i]; i++) {
    if (access(list[i], R_OK) == 0) {
      snprintf(out_path, out_sz, "%s", list[i]);
      return 1;
    }
  }
  return 0;
}

static int ensure_shape_pools(void) {
  if (!g_fe.shape_glyph_pool) {
    g_fe.shape_glyph_pool =
        (ShapedGlyph *)malloc((size_t)SHAPE_GLYPH_POOL_CAP * sizeof(ShapedGlyph));
  }
  if (!g_fe.shape_text_pool) {
    g_fe.shape_text_pool = (uint8_t *)malloc((size_t)SHAPE_TEXT_POOL_CAP);
  }
  return (g_fe.shape_glyph_pool != NULL && g_fe.shape_text_pool != NULL);
}

static void shape_pools_reset(void) {
  memset(g_fe.shape_cache, 0, sizeof(g_fe.shape_cache));
  g_fe.shape_glyph_used = 0;
  g_fe.shape_text_used = 0;
  g_fe.atlas_reset_gen++;
}

static void atlas_reset(void) {
  if (g_fe.atlas)
    memset(g_fe.atlas, 0, (size_t)FONT_ATLAS_W * FONT_ATLAS_H);
  memset(g_fe.glyph_cache, 0, sizeof(g_fe.glyph_cache));
  memset(g_fe.shape_cache, 0, sizeof(g_fe.shape_cache));
  g_fe.shape_glyph_used = 0;
  g_fe.shape_text_used = 0;
  g_fe.shelf_x = 1;
  g_fe.shelf_y = 1;
  g_fe.shelf_h = 0;
  g_fe.dirty_y0 = 0;
  g_fe.dirty_y1 = FONT_ATLAS_H;
  g_fe.atlas_ver++;
  g_fe.atlas_reset_gen++;
}

static void release_fc_and_handles(void) {
  if (g_fe.hb_buf && g_fe.hb_buffer_destroy) {
    g_fe.hb_buffer_destroy(g_fe.hb_buf);
    g_fe.hb_buf = NULL;
  }
  for (int s = 0; s < 3; s++) {
    void *hf = g_fe.hb_fonts[s];
    if (hf) {
      int dup = 0;
      for (int prev = 0; prev < s; prev++) {
        if (g_fe.hb_fonts[prev] == hf) {
          dup = 1;
          break;
        }
      }
      if (!dup && g_fe.hb_font_destroy)
        g_fe.hb_font_destroy(hf);
      g_fe.hb_fonts[s] = NULL;
    }
    FT_FaceRec *fc = g_fe.faces[s];
    if (fc) {
      int dup = 0;
      for (int prev = 0; prev < s; prev++) {
        if (g_fe.faces[prev] == fc) {
          dup = 1;
          break;
        }
      }
      if (!dup && g_fe.FT_Done_Face)
        g_fe.FT_Done_Face(fc);
      g_fe.faces[s] = NULL;
    }
  }
  if (g_fe.ft_instance && g_fe.FT_Done_FreeType) {
    g_fe.FT_Done_FreeType(g_fe.ft_instance);
    g_fe.ft_instance = NULL;
  }
  if (g_fe.fc_cfg && g_fe.fc_lib) {
    void (*FcConfigDestroy)(void *) = dlsym(g_fe.fc_lib, "FcConfigDestroy");
    if (FcConfigDestroy)
      FcConfigDestroy(g_fe.fc_cfg);
    g_fe.fc_cfg = NULL;
  }
  if (g_fe.fc_lib) {
    dlclose(g_fe.fc_lib);
    g_fe.fc_lib = NULL;
  }
  if (g_fe.hb_lib) {
    dlclose(g_fe.hb_lib);
    g_fe.hb_lib = NULL;
  }
  if (g_fe.ft_lib) {
    dlclose(g_fe.ft_lib);
    g_fe.ft_lib = NULL;
  }
}

static uint32_t normalize_fallback_cp(uint32_t cp) {
  switch (cp) {
  case 0x2019u: /* right single quotation mark */
  case 0x2018u: /* left single quotation mark */
  case 0x02BCu: /* modifier letter apostrophe (Ukrainian) */
  case 0x2032u: /* prime */
    return '\'';
  case 0x2013u: /* en dash */
  case 0x2014u: /* em dash */
    return '-';
  case 0x00A0u: /* non-breaking space */
    return ' ';
  default:
    return cp;
  }
}

static const EmbGlyph *emb_find_glyph_exact(uint32_t cp) {
  int lo = 0, hi = EMB_FONT_COUNT - 1;
  while (lo <= hi) {
    int mid = (lo + hi) >> 1;
    uint32_t mcp = EMB_GLYPHS[mid].cp;
    if (mcp == cp)
      return &EMB_GLYPHS[mid];
    if (mcp < cp)
      lo = mid + 1;
    else
      hi = mid - 1;
  }
  return NULL;
}

static const EmbGlyph *emb_find_glyph(uint32_t cp) {
  const EmbGlyph *g = emb_find_glyph_exact(cp);
  if (g)
    return g;
  uint32_t norm = normalize_fallback_cp(cp);
  if (norm != cp) {
    g = emb_find_glyph_exact(norm);
    if (g)
      return g;
  }
  return &EMB_GLYPHS['?' - 32];
}

static void init_embedded_font_fallback(void) {
  if (!g_fe.atlas) {
    g_fe.atlas = (uint8_t *)calloc(1, (size_t)FONT_ATLAS_W * FONT_ATLAS_H);
  }
  if (!g_fe.atlas || !ensure_shape_pools())
    return;
  g_fe.shelf_x = 1;
  g_fe.shelf_y = 1;
  g_fe.shelf_h = 0;
  g_fe.atlas_ver = 1;
  g_fe.dirty_y0 = 0;
  g_fe.dirty_y1 = 1;
  g_fe.embedded_mode = 1;
  g_fe.active = 1;
  snprintf(g_fe.info, sizeof(g_fe.info), "Embedded R8 (Liberation Sans UTF-8)");
}

static CachedGlyph get_or_rasterize_emb_glyph(int px_size, uint32_t cp) {
  uint64_t key = ((uint64_t)3u << 48) | ((uint64_t)(uint32_t)px_size << 32) | (uint64_t)cp;
  uint32_t idx = (uint32_t)((key ^ (key >> 17) ^ (key >> 33)) & (GLYPH_CACHE_CAP - 1));
  for (int probe = 0; probe < 16; probe++) {
    GlyphEntry *e = &g_fe.glyph_cache[(idx + probe) & (GLYPH_CACHE_CAP - 1)];
    if (e->used && e->key == key)
      return e->g;
    if (!e->used) {
      idx = (idx + probe) & (GLYPH_CACHE_CAP - 1);
      break;
    }
  }
  const EmbGlyph *eg = emb_find_glyph(cp);
  float scale = (float)px_size / (float)EMB_FONT_NATIVE_PX;
  CachedGlyph cg;
  memset(&cg, 0, sizeof(cg));
  int adv = (int)roundf((float)eg->adv * scale);
  if (adv < 1)
    adv = 1;
  cg.adv_x = (int16_t)adv;
  cg.left = (int16_t)roundf((float)eg->left * scale);
  cg.top = (int16_t)roundf((float)eg->top * scale);
  if (eg->w > 0 && eg->h > 0 && g_fe.atlas) {
    int dw = (int)ceilf((float)eg->w * scale);
    int dh = (int)ceilf((float)eg->h * scale);
    if (dw < 1)
      dw = 1;
    if (dh < 1)
      dh = 1;
    if (dw + 2 < FONT_ATLAS_W && dh + 2 < FONT_ATLAS_H) {
      if (g_fe.shelf_x + dw + 1 >= FONT_ATLAS_W) {
        g_fe.shelf_x = 1;
        g_fe.shelf_y += g_fe.shelf_h + 1;
        g_fe.shelf_h = 0;
      }
      if (g_fe.shelf_y + dh + 1 >= FONT_ATLAS_H) {
        atlas_reset();
        idx = (uint32_t)((key ^ (key >> 17) ^ (key >> 33)) & (GLYPH_CACHE_CAP - 1));
      }
      int ax = g_fe.shelf_x;
      int ay = g_fe.shelf_y;
      const uint8_t *sb = EMB_BITMAPS + eg->off;
      int sw = eg->w, sh = eg->h;
      for (int y = 0; y < dh; y++) {
        float fy = ((float)y + 0.5f) / scale - 0.5f;
        if (fy < 0.0f)
          fy = 0.0f;
        if (fy > (float)(sh - 1))
          fy = (float)(sh - 1);
        int y0 = (int)fy;
        int y1 = (y0 + 1 < sh) ? (y0 + 1) : y0;
        float wy = fy - (float)y0;
        uint8_t *drow = g_fe.atlas + (size_t)(ay + y) * FONT_ATLAS_W + ax;
        for (int x = 0; x < dw; x++) {
          float fx = ((float)x + 0.5f) / scale - 0.5f;
          if (fx < 0.0f)
            fx = 0.0f;
          if (fx > (float)(sw - 1))
            fx = (float)(sw - 1);
          int x0 = (int)fx;
          int x1 = (x0 + 1 < sw) ? (x0 + 1) : x0;
          float wx = fx - (float)x0;
          float v00 = sb[y0 * sw + x0], v10 = sb[y0 * sw + x1];
          float v01 = sb[y1 * sw + x0], v11 = sb[y1 * sw + x1];
          float v =
              (v00 * (1.0f - wx) + v10 * wx) * (1.0f - wy) + (v01 * (1.0f - wx) + v11 * wx) * wy;
          int iv = (int)(v + 0.5f);
          if (iv > 255)
            iv = 255;
          drow[x] = (uint8_t)iv;
        }
      }
      cg.ax = (uint16_t)ax;
      cg.ay = (uint16_t)ay;
      cg.bw = (uint16_t)dw;
      cg.bh = (uint16_t)dh;
      g_fe.shelf_x += dw + 1;
      if (dh > g_fe.shelf_h)
        g_fe.shelf_h = dh;
      if (g_fe.dirty_y1 == 0 || ay < g_fe.dirty_y0)
        g_fe.dirty_y0 = ay;
      if (ay + dh > g_fe.dirty_y1)
        g_fe.dirty_y1 = ay + dh;
      g_fe.atlas_ver++;
    }
  }
  GlyphEntry *slot_e = &g_fe.glyph_cache[idx];
  slot_e->key = key;
  slot_e->used = 1;
  slot_e->g = cg;
  return cg;
}

static void ui_font_init_locked(void) {
  if (g_fe.initialized)
    return;
  g_fe.initialized = 1;
  snprintf(g_fe.info, sizeof(g_fe.info), "Bitmap 8x8 fallback (ASCII)");

  const char *emb_env = getenv("TIVEN_EMBEDDED_FONT");
  if (emb_env && emb_env[0] != '\0' && emb_env[0] != '0') {
    init_embedded_font_fallback();
    return;
  }

  g_fe.ft_lib = dlopen("libfreetype.so.6", RTLD_LAZY | RTLD_LOCAL);
  if (!g_fe.ft_lib)
    g_fe.ft_lib = dlopen("libfreetype.so", RTLD_LAZY | RTLD_LOCAL);
  if (!g_fe.ft_lib)
    g_fe.ft_lib = dlopen("libft2.so", RTLD_LAZY | RTLD_LOCAL);
  if (!g_fe.ft_lib) {
    init_embedded_font_fallback();
    return;
  }

  g_fe.FT_Init_FreeType = dlsym(g_fe.ft_lib, "FT_Init_FreeType");
  g_fe.FT_Done_FreeType = dlsym(g_fe.ft_lib, "FT_Done_FreeType");
  g_fe.FT_New_Face = dlsym(g_fe.ft_lib, "FT_New_Face");
  g_fe.FT_Done_Face = dlsym(g_fe.ft_lib, "FT_Done_Face");
  g_fe.FT_Set_Pixel_Sizes = dlsym(g_fe.ft_lib, "FT_Set_Pixel_Sizes");
  g_fe.FT_Load_Glyph = dlsym(g_fe.ft_lib, "FT_Load_Glyph");
  g_fe.FT_Get_Char_Index = dlsym(g_fe.ft_lib, "FT_Get_Char_Index");
  if (!g_fe.FT_Init_FreeType || !g_fe.FT_New_Face || !g_fe.FT_Set_Pixel_Sizes ||
      !g_fe.FT_Load_Glyph) {
    release_fc_and_handles();
    init_embedded_font_fallback();
    return;
  }
  if (g_fe.FT_Init_FreeType(&g_fe.ft_instance) != 0) {
    release_fc_and_handles();
    init_embedded_font_fallback();
    return;
  }

  g_fe.hb_lib = dlopen("libharfbuzz.so.0", RTLD_LAZY | RTLD_LOCAL);
  if (!g_fe.hb_lib)
    g_fe.hb_lib = dlopen("libharfbuzz.so", RTLD_LAZY | RTLD_LOCAL);
  if (!g_fe.hb_lib)
    g_fe.hb_lib = dlopen("libharfbuzz_ng.so", RTLD_LAZY | RTLD_LOCAL);
  if (g_fe.hb_lib) {
    g_fe.hb_ft_font_create_referenced = dlsym(g_fe.hb_lib, "hb_ft_font_create_referenced");
    g_fe.hb_ft_font_changed = dlsym(g_fe.hb_lib, "hb_ft_font_changed");
    g_fe.hb_font_destroy = dlsym(g_fe.hb_lib, "hb_font_destroy");
    g_fe.hb_buffer_create = dlsym(g_fe.hb_lib, "hb_buffer_create");
    g_fe.hb_buffer_destroy = dlsym(g_fe.hb_lib, "hb_buffer_destroy");
    g_fe.hb_buffer_clear_contents = dlsym(g_fe.hb_lib, "hb_buffer_clear_contents");
    g_fe.hb_buffer_add_utf8 = dlsym(g_fe.hb_lib, "hb_buffer_add_utf8");
    g_fe.hb_buffer_guess_segment_properties =
        dlsym(g_fe.hb_lib, "hb_buffer_guess_segment_properties");
    g_fe.hb_shape = dlsym(g_fe.hb_lib, "hb_shape");
    g_fe.hb_buffer_get_glyph_infos = dlsym(g_fe.hb_lib, "hb_buffer_get_glyph_infos");
    g_fe.hb_buffer_get_glyph_positions = dlsym(g_fe.hb_lib, "hb_buffer_get_glyph_positions");
    if (g_fe.hb_buffer_create)
      g_fe.hb_buf = g_fe.hb_buffer_create();
  }

  /* Detect OS UI font family and check local path cache. */
  char os_fam[128] = {0};
  detect_os_ui_font_family(os_fam, sizeof(os_fam));

  char paths[3][512];
  memset(paths, 0, sizeof(paths));
  int from_cache = load_cached_font_paths(os_fam, paths);

  if (!from_cache) {
    /* Resolve custom OS UI fonts once via lazy Fontconfig and cache the path. */
    int use_fc_first = (os_fam[0] != '\0' && strcasecmp(os_fam, "Noto Sans") != 0);
    char q_sans[192], q_bold[192];
    if (os_fam[0]) {
      snprintf(q_sans, sizeof(q_sans), "%s:lang=uk", os_fam);
      snprintf(q_bold, sizeof(q_bold), "%s:weight=bold:lang=uk", os_fam);
    } else {
      snprintf(q_sans, sizeof(q_sans), "sans-serif:lang=uk");
      snprintf(q_bold, sizeof(q_bold), "sans-serif:weight=bold:lang=uk");
    }
    const char *fc_queries[3] = {q_sans, q_bold, "monospace:lang=uk"};

    for (int s = 0; s < 3; s++) {
      if (use_fc_first && s < 2) {
        if (!resolve_fontconfig(fc_queries[s], paths[s], sizeof(paths[s]))) {
          find_direct_system_font(s, paths[s], sizeof(paths[s]));
        }
      } else {
        if (!find_direct_system_font(s, paths[s], sizeof(paths[s]))) {
          resolve_fontconfig(fc_queries[s], paths[s], sizeof(paths[s]));
        }
      }
    }
    if (paths[0][0] && paths[1][0] && paths[2][0]) {
      save_cached_font_paths(os_fam, paths);
    }
  }

  for (int s = 0; s < 3; s++) {
    if (paths[s][0]) {
      if (g_fe.FT_New_Face(g_fe.ft_instance, paths[s], 0, &g_fe.faces[s]) == 0 && g_fe.faces[s]) {
        g_fe.FT_Set_Pixel_Sizes(g_fe.faces[s], 0, 16);
        g_fe.cur_px[s] = 16;
        if (g_fe.hb_ft_font_create_referenced) {
          g_fe.hb_fonts[s] = g_fe.hb_ft_font_create_referenced(g_fe.faces[s]);
        }
      }
    }
  }

  if (!g_fe.faces[0]) {
    g_fe.faces[0] = g_fe.faces[1] ? g_fe.faces[1] : g_fe.faces[2];
    g_fe.hb_fonts[0] = g_fe.hb_fonts[1] ? g_fe.hb_fonts[1] : g_fe.hb_fonts[2];
  }
  if (!g_fe.faces[0]) {
    release_fc_and_handles();
    init_embedded_font_fallback();
    return;
  }

  g_fe.atlas = (uint8_t *)calloc((size_t)FONT_ATLAS_W * FONT_ATLAS_H, 1);
  if (!g_fe.atlas || !ensure_shape_pools()) {
    free(g_fe.atlas);
    g_fe.atlas = NULL;
    free(g_fe.shape_glyph_pool);
    g_fe.shape_glyph_pool = NULL;
    free(g_fe.shape_text_pool);
    g_fe.shape_text_pool = NULL;
    release_fc_and_handles();
    return;
  }
  g_fe.shelf_x = 1;
  g_fe.shelf_y = 1;
  g_fe.shelf_h = 0;
  g_fe.atlas_ver = 1;
  g_fe.dirty_y0 = 0;
  g_fe.dirty_y1 = 1;
  g_fe.active = 1;

  const char *fam = g_fe.faces[0]->family_name ? g_fe.faces[0]->family_name : "System Sans";
  snprintf(g_fe.info, sizeof(g_fe.info), "FreeType%s (%s%s)",
           (g_fe.hb_buf && g_fe.hb_fonts[0]) ? " + HarfBuzz" : "", fam,
           from_cache ? ", cached" : "");
}

void ui_font_init(void) {
  FONT_LOCK();
  ui_font_init_locked();
  FONT_UNLOCK();
}

void ui_font_shutdown(void) {
  FONT_LOCK();
  if (!g_fe.initialized) {
    FONT_UNLOCK();
    return;
  }
  release_fc_and_handles();
  free(g_fe.atlas);
  free(g_fe.shape_glyph_pool);
  free(g_fe.shape_text_pool);
  memset(&g_fe, 0, sizeof(g_fe));
  FONT_UNLOCK();
}

const char *ui_font_info(void) {
  FONT_LOCK();
  if (!g_fe.initialized)
    ui_font_init_locked();
  const char *info = g_fe.info;
  FONT_UNLOCK();
  return info;
}

int font_engine_is_active(void) {
  FONT_LOCK();
  if (!g_fe.initialized)
    ui_font_init_locked();
  int active = g_fe.active;
  FONT_UNLOCK();
  return active;
}

const uint8_t *font_atlas_pixels(int *out_w, int *out_h) {
  FONT_LOCK();
  if (out_w)
    *out_w = FONT_ATLAS_W;
  if (out_h)
    *out_h = FONT_ATLAS_H;
  const uint8_t *px = g_fe.atlas;
  FONT_UNLOCK();
  return px;
}

uint32_t font_atlas_version(void) {
  FONT_LOCK();
  uint32_t ver = g_fe.atlas_ver;
  FONT_UNLOCK();
  return ver;
}

uint32_t font_atlas_reset_gen(void) {
  FONT_LOCK();
  uint32_t gen = g_fe.atlas_reset_gen;
  FONT_UNLOCK();
  return gen;
}

void font_begin_frame(void) {
  FONT_LOCK();
  g_fe.frame_start_tick = g_fe.shape_tick + 1u;
  FONT_UNLOCK();
}

void font_atlas_dirty_rows(int *out_y0, int *out_y1) {
  FONT_LOCK();
  if (out_y0)
    *out_y0 = g_fe.dirty_y0;
  if (out_y1)
    *out_y1 = g_fe.dirty_y1;
  FONT_UNLOCK();
}

static int resolve_slot(int font_id) {
  if (font_id < 0 || font_id > 2)
    font_id = 0;
  if (!g_fe.faces[font_id])
    font_id = 0;
  return font_id;
}

static void ensure_pixel_size(int slot, int px_size) {
  if (px_size < 8)
    px_size = 8;
  if (px_size > 96)
    px_size = 96;
  if (g_fe.cur_px[slot] == px_size)
    return;
  g_fe.FT_Set_Pixel_Sizes(g_fe.faces[slot], 0, (unsigned int)px_size);
  g_fe.cur_px[slot] = px_size;
  if (g_fe.hb_fonts[slot]) {
    if (g_fe.hb_ft_font_changed) {
      g_fe.hb_ft_font_changed(g_fe.hb_fonts[slot]);
    } else if (g_fe.hb_font_destroy && g_fe.hb_ft_font_create_referenced) {
      g_fe.hb_font_destroy(g_fe.hb_fonts[slot]);
      g_fe.hb_fonts[slot] = g_fe.hb_ft_font_create_referenced(g_fe.faces[slot]);
    }
  }
}

static CachedGlyph get_or_rasterize_glyph(int slot, int px_size, uint32_t glyph_id) {
  uint64_t key =
      ((uint64_t)(uint32_t)slot << 48) | ((uint64_t)(uint32_t)px_size << 32) | (uint64_t)glyph_id;
  uint32_t idx = (uint32_t)((key ^ (key >> 17) ^ (key >> 33)) & (GLYPH_CACHE_CAP - 1));
  for (int probe = 0; probe < 16; probe++) {
    GlyphEntry *e = &g_fe.glyph_cache[(idx + probe) & (GLYPH_CACHE_CAP - 1)];
    if (e->used && e->key == key)
      return e->g;
    if (!e->used) {
      idx = (idx + probe) & (GLYPH_CACHE_CAP - 1);
      break;
    }
  }

  CachedGlyph cg;
  memset(&cg, 0, sizeof(cg));
  ensure_pixel_size(slot, px_size);
  FT_FaceRec *face = g_fe.faces[slot];
  if (g_fe.FT_Load_Glyph(face, glyph_id, FT_LOAD_RENDER | FT_LOAD_TARGET_LIGHT) != 0) {
    return cg;
  }

  FT_GlyphSlotRec *gs = face->glyph;
  int bw = (int)gs->bitmap.width;
  int bh = (int)gs->bitmap.rows;
  cg.bw = (uint16_t)bw;
  cg.bh = (uint16_t)bh;
  cg.left = (int16_t)gs->bitmap_left;
  cg.top = (int16_t)gs->bitmap_top;
  cg.adv_x = (int16_t)((gs->advance.x + 32) >> 6);

  if (bw > 0 && bh > 0 && gs->bitmap.buffer && g_fe.atlas && bw + 2 < FONT_ATLAS_W &&
      bh + 2 < FONT_ATLAS_H) {
    if (g_fe.shelf_x + bw + 1 >= FONT_ATLAS_W) {
      g_fe.shelf_x = 1;
      g_fe.shelf_y += g_fe.shelf_h + 1;
      g_fe.shelf_h = 0;
    }
    if (g_fe.shelf_y + bh + 1 >= FONT_ATLAS_H) {
      atlas_reset();
      idx = (uint32_t)((key ^ (key >> 17) ^ (key >> 33)) & (GLYPH_CACHE_CAP - 1));
    }

    int ax = g_fe.shelf_x;
    int ay = g_fe.shelf_y;
    int pitch = gs->bitmap.pitch;
    for (int row = 0; row < bh; row++) {
      const uint8_t *src = (pitch >= 0) ? (gs->bitmap.buffer + row * pitch)
                                        : (gs->bitmap.buffer + (bh - 1 - row) * (-pitch));
      uint8_t *dst = g_fe.atlas + (size_t)(ay + row) * FONT_ATLAS_W + ax;
      if (gs->bitmap.pixel_mode == FT_PIXEL_MODE_MONO) {
        for (int col = 0; col < bw; col++) {
          dst[col] = (src[col >> 3] & (0x80u >> (col & 7))) ? 255 : 0;
        }
      } else {
        memcpy(dst, src, (size_t)bw);
      }
    }
    cg.ax = (uint16_t)ax;
    cg.ay = (uint16_t)ay;
    g_fe.shelf_x += bw + 1;
    if (bh > g_fe.shelf_h)
      g_fe.shelf_h = bh;

    if (g_fe.dirty_y1 == 0 || ay < g_fe.dirty_y0)
      g_fe.dirty_y0 = ay;
    if (ay + bh > g_fe.dirty_y1)
      g_fe.dirty_y1 = ay + bh;
    g_fe.atlas_ver++;
  }

  GlyphEntry *slot_e = &g_fe.glyph_cache[idx];
  slot_e->key = key;
  slot_e->used = 1;
  slot_e->g = cg;
  return cg;
}

static uint32_t decode_utf8(const uint8_t *s, int len, int *pos) {
  if (*pos >= len)
    return 0;
  uint8_t c = s[*pos];
  if (c < 0x80) {
    (*pos)++;
    return c;
  }
  if ((c & 0xE0) == 0xC0 && *pos + 1 < len) {
    uint32_t cp = ((uint32_t)(c & 0x1F) << 6) | (s[*pos + 1] & 0x3F);
    *pos += 2;
    return cp;
  }
  if ((c & 0xF0) == 0xE0 && *pos + 2 < len) {
    uint32_t cp =
        ((uint32_t)(c & 0x0F) << 12) | ((uint32_t)(s[*pos + 1] & 0x3F) << 6) | (s[*pos + 2] & 0x3F);
    *pos += 3;
    return cp;
  }
  if ((c & 0xF8) == 0xF0 && *pos + 3 < len) {
    uint32_t cp = ((uint32_t)(c & 0x07) << 18) | ((uint32_t)(s[*pos + 1] & 0x3F) << 12) |
                  ((uint32_t)(s[*pos + 2] & 0x3F) << 6) | (s[*pos + 3] & 0x3F);
    *pos += 4;
    return cp;
  }
  (*pos)++;
  return '?';
}

static ShapeEntry *find_or_pick_shape_slot(uint32_t base, uint64_t h, int slot, int px_size,
                                           const uint8_t *utf8, int len, int *out_hit) {
  ShapeEntry *se = NULL;
  ShapeEntry *oldest_prev = NULL;
  ShapeEntry *oldest_any = NULL;
  for (int probe = 0; probe < 16; probe++) {
    ShapeEntry *cand = &g_fe.shape_cache[(base + probe) & (SHAPE_CACHE_CAP - 1)];
    if (cand->used && cand->hash == h && cand->font_id == slot && cand->px_size == px_size &&
        cand->len == len && g_fe.shape_text_pool &&
        memcmp(g_fe.shape_text_pool + cand->text_off, utf8, (size_t)len) == 0) {
      cand->last_use = g_fe.shape_tick;
      *out_hit = 1;
      return cand;
    }
    if (!cand->used && !se) {
      se = cand;
      break;
    }
    if (cand->last_use < g_fe.frame_start_tick) {
      if (!oldest_prev || cand->last_use < oldest_prev->last_use)
        oldest_prev = cand;
    }
    if (!oldest_any || cand->last_use < oldest_any->last_use)
      oldest_any = cand;
  }
  *out_hit = 0;
  if (se)
    return se;
  return oldest_prev ? oldest_prev : oldest_any;
}

static int commit_shape_entry(ShapeEntry **p_se, uint32_t base, uint64_t h, int slot, int px_size,
                              const uint8_t *utf8, int len, const ShapedRun *tmp_run,
                              const ShapedGlyph *tmp_glyphs) {
  if (!ensure_shape_pools())
    return 0;
  ShapeEntry *se = *p_se;
  uint32_t gcount = (uint32_t)(tmp_run->count > 0 ? tmp_run->count : 0);
  uint32_t ulen = (uint32_t)(len > 0 ? len : 0);

  uint32_t g_off;
  uint32_t t_off;
  int reuse_g = (se->used && gcount <= (uint32_t)se->run.count);
  int reuse_t = (se->used && ulen <= (uint32_t)se->len);

  if ((!reuse_g && g_fe.shape_glyph_used + gcount > SHAPE_GLYPH_POOL_CAP) ||
      (!reuse_t && g_fe.shape_text_used + ulen > SHAPE_TEXT_POOL_CAP)) {
    shape_pools_reset();
    int hit = 0;
    se = find_or_pick_shape_slot(base, h, slot, px_size, utf8, len, &hit);
    reuse_g = 0;
    reuse_t = 0;
    *p_se = se;
    if (gcount > SHAPE_GLYPH_POOL_CAP || ulen > SHAPE_TEXT_POOL_CAP)
      return 0;
  }

  if (reuse_g) {
    g_off = se->glyph_off;
  } else {
    g_off = g_fe.shape_glyph_used;
    g_fe.shape_glyph_used += gcount;
  }
  if (reuse_t) {
    t_off = se->text_off;
  } else {
    t_off = g_fe.shape_text_used;
    g_fe.shape_text_used += ulen;
  }

  if (gcount > 0) {
    memcpy(g_fe.shape_glyph_pool + g_off, tmp_glyphs, (size_t)gcount * sizeof(ShapedGlyph));
  }
  if (ulen > 0) {
    memcpy(g_fe.shape_text_pool + t_off, utf8, (size_t)ulen);
  }

  se->run = *tmp_run;
  se->run.hash = h;
  se->run.glyphs = g_fe.shape_glyph_pool + g_off;
  se->glyph_off = g_off;
  se->text_off = t_off;
  se->hash = h;
  se->font_id = slot;
  se->px_size = px_size;
  se->len = len;
  se->used = 1;
  se->last_use = g_fe.shape_tick;
  return 1;
}

static const ShapedRun *font_shape_text_impl(const uint8_t *utf8, int len, int font_id,
                                             int px_size) {
  if (!g_fe.initialized)
    ui_font_init_locked();
  if (!g_fe.active || !utf8 || len <= 0)
    return NULL;

  int slot = resolve_slot(font_id);
  if (px_size < 8)
    px_size = 8;
  if (px_size > 96)
    px_size = 96;
  if (len > SHAPE_KEY_MAX)
    len = SHAPE_KEY_MAX;

  uint64_t h = fnv1a_64(utf8, len, slot, px_size);
  uint32_t base = (uint32_t)(h & (SHAPE_CACHE_CAP - 1));
  g_fe.shape_tick++;
  int hit = 0;
  ShapeEntry *se = find_or_pick_shape_slot(base, h, slot, px_size, utf8, len, &hit);
  if (hit)
    return &se->run;

  ShapedRun tmp_run;
  ShapedGlyph tmp_glyphs[FONT_MAX_SHAPED_GLYPHS];
  for (int attempt = 0; attempt < 2; attempt++) {
    uint32_t gen_start = g_fe.atlas_reset_gen;
    tmp_run.count = 0;
    tmp_run.width = 0.0f;
    tmp_run.hash = h;
    tmp_run.monotonic = 1;
    tmp_run.glyphs = NULL;

    if (g_fe.embedded_mode) {
      float scale = (float)px_size / (float)EMB_FONT_NATIVE_PX;
      tmp_run.ascent = roundf((float)EMB_FONT_ASCENT * scale);
      tmp_run.height = roundf((float)(EMB_FONT_ASCENT + EMB_FONT_DESCENT) * scale);
      if (tmp_run.height < (float)px_size)
        tmp_run.height = (float)px_size;
      float pen_x = 0.0f;
      int pos = 0;
      while (pos < len && tmp_run.count < FONT_MAX_SHAPED_GLYPHS) {
        uint32_t cp = decode_utf8(utf8, len, &pos);
        ShapedGlyph *sg = &tmp_glyphs[tmp_run.count++];
        sg->glyph_id = cp;
        sg->x_off = 0;
        sg->y_off = 0;
        sg->g = get_or_rasterize_emb_glyph(px_size, cp);
        sg->x_adv = sg->g.adv_x;
        if (sg->x_adv < 0 || sg->g.left < -4)
          tmp_run.monotonic = 0;
        pen_x += (float)sg->x_adv;
      }
      tmp_run.width = pen_x;
    } else {
      ensure_pixel_size(slot, px_size);
      FT_FaceRec *face = g_fe.faces[slot];

      float upem = face->units_per_EM > 0 ? (float)face->units_per_EM : 1000.0f;
      float asc = (float)face->ascender * (float)px_size / upem;
      float desc = -(float)face->descender * (float)px_size / upem;
      if (asc < (float)px_size * 0.7f)
        asc = (float)px_size * 0.8f;
      tmp_run.ascent = roundf(asc);
      tmp_run.height = roundf(asc + desc);
      if (tmp_run.height < (float)px_size)
        tmp_run.height = (float)px_size;

      float pen_x = 0.0f;
      if (g_fe.hb_buf && g_fe.hb_fonts[slot] && g_fe.hb_shape) {
        g_fe.hb_buffer_clear_contents(g_fe.hb_buf);
        g_fe.hb_buffer_add_utf8(g_fe.hb_buf, (const char *)utf8, len, 0, len);
        g_fe.hb_buffer_guess_segment_properties(g_fe.hb_buf);
        g_fe.hb_shape(g_fe.hb_fonts[slot], g_fe.hb_buf, NULL, 0);

        unsigned int count = 0;
        hb_glyph_info_t *infos = g_fe.hb_buffer_get_glyph_infos(g_fe.hb_buf, &count);
        hb_glyph_position_t *pos = g_fe.hb_buffer_get_glyph_positions(g_fe.hb_buf, &count);
        if (count > FONT_MAX_SHAPED_GLYPHS)
          count = FONT_MAX_SHAPED_GLYPHS;

        for (unsigned int i = 0; i < count; i++) {
          ShapedGlyph *sg = &tmp_glyphs[tmp_run.count++];
          sg->glyph_id = infos[i].codepoint;
          if (sg->glyph_id == 0 && g_fe.FT_Get_Char_Index) {
            int cp_pos = (int)infos[i].cluster;
            if (cp_pos >= 0 && cp_pos < len) {
              uint32_t orig_cp = decode_utf8(utf8, len, &cp_pos);
              uint32_t norm_cp = normalize_fallback_cp(orig_cp);
              if (norm_cp != orig_cp) {
                uint32_t alt = g_fe.FT_Get_Char_Index(face, norm_cp);
                if (alt != 0)
                  sg->glyph_id = alt;
              }
            }
          }
          sg->x_off = (int16_t)((pos[i].x_offset + 32) >> 6);
          sg->y_off = (int16_t)((pos[i].y_offset + 32) >> 6);
          sg->x_adv = (int16_t)((pos[i].x_advance + 32) >> 6);
          sg->g = get_or_rasterize_glyph(slot, px_size, sg->glyph_id);
          if (sg->x_adv < 0 || sg->x_off + sg->g.left < -4)
            tmp_run.monotonic = 0;
          pen_x += (float)sg->x_adv;
        }
      } else if (g_fe.FT_Get_Char_Index) {
        int p = 0;
        while (p < len && tmp_run.count < FONT_MAX_SHAPED_GLYPHS) {
          uint32_t cp = decode_utf8(utf8, len, &p);
          uint32_t gid = g_fe.FT_Get_Char_Index(face, cp);
          if (gid == 0) {
            uint32_t norm = normalize_fallback_cp(cp);
            if (norm != cp)
              gid = g_fe.FT_Get_Char_Index(face, norm);
          }
          ShapedGlyph *sg = &tmp_glyphs[tmp_run.count++];
          sg->glyph_id = gid;
          sg->x_off = 0;
          sg->y_off = 0;
          sg->g = get_or_rasterize_glyph(slot, px_size, gid);
          sg->x_adv = sg->g.adv_x;
          if (sg->x_adv < 0 || sg->g.left < -4)
            tmp_run.monotonic = 0;
          pen_x += (float)sg->x_adv;
        }
      }
      tmp_run.width = pen_x;
    }

    if (g_fe.atlas_reset_gen == gen_start)
      break;
    if (attempt == 0) {
      se = find_or_pick_shape_slot(base, h, slot, px_size, utf8, len, &hit);
    }
  }

  if (!commit_shape_entry(&se, base, h, slot, px_size, utf8, len, &tmp_run, tmp_glyphs))
    return NULL;
  return &se->run;
}

void font_shape_batch_begin(void) {
  FONT_LOCK();
  if (!g_fe.initialized)
    ui_font_init_locked();
  g_fe.frame_start_tick = g_fe.shape_tick + 1u;
}

const ShapedRun *font_shape_text_locked(const uint8_t *utf8, int len, int font_id, int px_size) {
  return font_shape_text_impl(utf8, len, font_id, px_size);
}

void font_shape_batch_end(void) { FONT_UNLOCK(); }

const ShapedRun *font_shape_text(const uint8_t *utf8, int len, int font_id, int px_size) {
  FONT_LOCK();
  const ShapedRun *r = font_shape_text_impl(utf8, len, font_id, px_size);
  FONT_UNLOCK();
  return r;
}

void ui_measure_text(const char *utf8, int len, int font_id, int px_size, float *out_w,
                     float *out_h) {
  FONT_LOCK();
  if (!g_fe.initialized)
    ui_font_init_locked();
  if (!utf8 || len <= 0) {
    FONT_UNLOCK();
    if (out_w)
      *out_w = 0.0f;
    if (out_h)
      *out_h = (float)(px_size > 0 ? px_size : 14);
    return;
  }
  if (g_fe.active) {
    const ShapedRun *r = font_shape_text_impl((const uint8_t *)utf8, len, font_id, px_size);
    if (r) {
      float rw = r->width;
      float rh = r->height;
      FONT_UNLOCK();
      if (out_w)
        *out_w = rw;
      if (out_h)
        *out_h = rh;
      return;
    }
  }
  FONT_UNLOCK();
  int scale = px_size / 8;
  if (scale < 1)
    scale = 1;
  if (out_w)
    *out_w = (float)(len * 8 * scale);
  if (out_h)
    *out_h = (float)(8 * scale);
}

/* GPU SDF glyph generator (8-bit signed distance field into shared R8 atlas) */
static void compute_glyph_sdf(const uint8_t *src, int bw, int bh, int pitch, int mono,
                              uint8_t *out_sdf, int spread) {
  if (bw <= 0 || bh <= 0 || bw > 512 || bh > 512 || spread < 0 || spread > 32)
    return;
  int sw = bw + spread * 2;
  int sh = bh + spread * 2;
  float max_d = spread > 0 ? (float)spread : 1.0f;
  /* Small fixed-stack or temp buffer for binary occupancy */
  uint8_t *inside = (uint8_t *)calloc((size_t)sw * (size_t)sh, 1);
  if (!inside)
    return;

  for (int y = 0; y < bh; y++) {
    const uint8_t *row = (pitch >= 0) ? (src + y * pitch) : (src + (bh - 1 - y) * (-pitch));
    for (int x = 0; x < bw; x++) {
      uint8_t v = mono ? ((row[x >> 3] & (0x80u >> (x & 7))) ? 255 : 0) : row[x];
      if (v >= 128) {
        inside[(y + spread) * sw + (x + spread)] = 1;
      }
    }
  }

  int rad = spread + 1;
  for (int y = 0; y < sh; y++) {
    for (int x = 0; x < sw; x++) {
      uint8_t cur = inside[y * sw + x];
      int best_d2 = rad * rad;
      int y0 = y - rad;
      if (y0 < 0)
        y0 = 0;
      int y1 = y + rad;
      if (y1 >= sh)
        y1 = sh - 1;
      int x0 = x - rad;
      if (x0 < 0)
        x0 = 0;
      int x1 = x + rad;
      if (x1 >= sw)
        x1 = sw - 1;
      for (int ny = y0; ny <= y1; ny++) {
        int dy = ny - y;
        int dy2 = dy * dy;
        if (dy2 >= best_d2)
          continue;
        const uint8_t *nrow = inside + ny * sw;
        for (int nx = x0; nx <= x1; nx++) {
          if (nrow[nx] != cur) {
            int dx = nx - x;
            int d2 = dx * dx + dy2;
            if (d2 < best_d2)
              best_d2 = d2;
          }
        }
      }
      float d = sqrtf((float)best_d2);
      float sd = cur ? d : -d;
      float norm = 0.5f + (sd / (2.0f * max_d));
      if (norm < 0.0f)
        norm = 0.0f;
      if (norm > 1.0f)
        norm = 1.0f;
      out_sdf[y * sw + x] = (uint8_t)(norm * 255.0f + 0.5f);
    }
  }
  free(inside);
}

static CachedGlyph get_or_rasterize_sdf_glyph(int slot, uint32_t glyph_id) {
  uint64_t key = (1ULL << 60) | ((uint64_t)(uint32_t)slot << 48) |
                 ((uint64_t)FONT_SDF_REF_PX << 32) | (uint64_t)glyph_id;
  uint32_t idx = (uint32_t)((key ^ (key >> 17) ^ (key >> 33)) & (GLYPH_CACHE_CAP - 1));
  for (int probe = 0; probe < 16; probe++) {
    GlyphEntry *e = &g_fe.glyph_cache[(idx + probe) & (GLYPH_CACHE_CAP - 1)];
    if (e->used && e->key == key)
      return e->g;
    if (!e->used) {
      idx = (idx + probe) & (GLYPH_CACHE_CAP - 1);
      break;
    }
  }

  CachedGlyph cg;
  memset(&cg, 0, sizeof(cg));
  ensure_pixel_size(slot, FONT_SDF_REF_PX);
  FT_FaceRec *face = g_fe.faces[slot];
  if (g_fe.FT_Load_Glyph(face, glyph_id, FT_LOAD_RENDER | FT_LOAD_TARGET_LIGHT) != 0) {
    return cg;
  }

  FT_GlyphSlotRec *gs = face->glyph;
  int bw = (int)gs->bitmap.width;
  int bh = (int)gs->bitmap.rows;
  int sp = FONT_SDF_SPREAD;
  cg.adv_x = (int16_t)((gs->advance.x + 32) >> 6);

  if (bw > 0 && bh > 0 && bw <= 512 && bh <= 512 && gs->bitmap.buffer && g_fe.atlas &&
      bw + sp * 2 + 2 < FONT_ATLAS_W && bh + sp * 2 + 2 < FONT_ATLAS_H) {
    int sw = bw + sp * 2;
    int sh = bh + sp * 2;
    cg.bw = (uint16_t)sw;
    cg.bh = (uint16_t)sh;
    cg.left = (int16_t)(gs->bitmap_left - sp);
    cg.top = (int16_t)(gs->bitmap_top + sp);

    if (g_fe.shelf_x + sw + 1 >= FONT_ATLAS_W) {
      g_fe.shelf_x = 1;
      g_fe.shelf_y += g_fe.shelf_h + 1;
      g_fe.shelf_h = 0;
    }
    if (g_fe.shelf_y + sh + 1 >= FONT_ATLAS_H) {
      atlas_reset();
      idx = (uint32_t)((key ^ (key >> 17) ^ (key >> 33)) & (GLYPH_CACHE_CAP - 1));
    }

    uint8_t *tmp = (uint8_t *)malloc((size_t)sw * (size_t)sh);
    if (tmp) {
      compute_glyph_sdf(gs->bitmap.buffer, bw, bh, gs->bitmap.pitch,
                        gs->bitmap.pixel_mode == FT_PIXEL_MODE_MONO, tmp, sp);
      int ax = g_fe.shelf_x;
      int ay = g_fe.shelf_y;
      for (int row = 0; row < sh; row++) {
        memcpy(g_fe.atlas + (size_t)(ay + row) * FONT_ATLAS_W + ax, tmp + (size_t)row * (size_t)sw,
               (size_t)sw);
      }
      free(tmp);
      cg.ax = (uint16_t)ax;
      cg.ay = (uint16_t)ay;
      g_fe.shelf_x += sw + 1;
      if (sh > g_fe.shelf_h)
        g_fe.shelf_h = sh;
      if (g_fe.dirty_y1 == 0 || ay < g_fe.dirty_y0)
        g_fe.dirty_y0 = ay;
      if (ay + sh > g_fe.dirty_y1)
        g_fe.dirty_y1 = ay + sh;
      g_fe.atlas_ver++;
    } else {
      cg.bw = 0;
      cg.bh = 0;
    }
  }

  GlyphEntry *slot_e = &g_fe.glyph_cache[idx];
  slot_e->key = key;
  slot_e->used = 1;
  slot_e->g = cg;
  return cg;
}

static const ShapedRun *font_shape_text_sdf_impl(const uint8_t *utf8, int len, int font_id) {
  if (!g_fe.initialized)
    ui_font_init_locked();
  if (!g_fe.active || !utf8 || len <= 0)
    return NULL;
  if (g_fe.embedded_mode || !g_fe.FT_Get_Char_Index)
    return font_shape_text_impl(utf8, len, font_id, FONT_SDF_REF_PX);
  int slot = resolve_slot(font_id);
  int key_px = FONT_SDF_REF_PX | 0x4000;
  if (len > SHAPE_KEY_MAX)
    len = SHAPE_KEY_MAX;

  uint64_t h = fnv1a_64(utf8, len, slot, key_px);
  uint32_t base = (uint32_t)(h & (SHAPE_CACHE_CAP - 1));
  g_fe.shape_tick++;
  int hit = 0;
  ShapeEntry *dst = find_or_pick_shape_slot(base, h, slot, key_px, utf8, len, &hit);
  if (hit)
    return &dst->run;

  ShapedRun tmp_run;
  ShapedGlyph tmp_glyphs[FONT_MAX_SHAPED_GLYPHS];
  for (int attempt = 0; attempt < 2; attempt++) {
    uint32_t gen_start = g_fe.atlas_reset_gen;
    tmp_run.count = 0;
    tmp_run.width = 0.0f;
    tmp_run.hash = h;
    tmp_run.monotonic = 1;
    tmp_run.glyphs = NULL;
    ensure_pixel_size(slot, FONT_SDF_REF_PX);
    FT_FaceRec *face = g_fe.faces[slot];
    tmp_run.ascent = (float)FONT_SDF_REF_PX * 0.82f;
    tmp_run.height = (float)FONT_SDF_REF_PX * 1.18f;
    if (tmp_run.height < (float)FONT_SDF_REF_PX)
      tmp_run.height = (float)FONT_SDF_REF_PX;

    int pos = 0;
    float pen_x = 0.0f;
    while (pos < len && tmp_run.count < FONT_MAX_SHAPED_GLYPHS) {
      uint32_t cp = decode_utf8(utf8, len, &pos);
      uint32_t gid = g_fe.FT_Get_Char_Index(face, cp);
      CachedGlyph cg = get_or_rasterize_sdf_glyph(slot, gid);
      ShapedGlyph *sg = &tmp_glyphs[tmp_run.count++];
      sg->glyph_id = gid;
      sg->x_off = 0;
      sg->y_off = 0;
      sg->x_adv = cg.adv_x;
      sg->g = cg;
      if (sg->x_adv < 0 || sg->g.left < -4)
        tmp_run.monotonic = 0;
      pen_x += (float)cg.adv_x;
    }
    tmp_run.width = pen_x;
    if (g_fe.atlas_reset_gen == gen_start)
      break;
    if (attempt == 0) {
      dst = find_or_pick_shape_slot(base, h, slot, key_px, utf8, len, &hit);
    }
  }

  if (!commit_shape_entry(&dst, base, h, slot, key_px, utf8, len, &tmp_run, tmp_glyphs))
    return NULL;
  return &dst->run;
}

const ShapedRun *font_shape_text_sdf(const uint8_t *utf8, int len, int font_id) {
  FONT_LOCK();
  const ShapedRun *r = font_shape_text_sdf_impl(utf8, len, font_id);
  FONT_UNLOCK();
  return r;
}

#endif /* !_WIN32 */
