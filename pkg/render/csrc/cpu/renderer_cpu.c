#ifndef _WIN32
#define _GNU_SOURCE
#endif
#include "../common/ui_common.h"
#include "font_engine.h"
#include "texture_cache.h"
#include "font8x8.h"

#include <stdlib.h>
#include <string.h>
#include <stdio.h>
#include <math.h>
#include <time.h>
#ifdef _WIN32
#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#include <windows.h>
#include <malloc.h>
#else
#include <pthread.h>
#endif

#if defined(__AVX2__)
#include <immintrin.h>
#elif defined(__SSE2__)
#include <emmintrin.h>
#elif defined(__ARM_NEON) || defined(__aarch64__)
#include <arm_neon.h>
#endif

#define TILE_W 64
#define TILE_H 32
#define STRIDE_ALIGN_PX 64 /* 256 bytes (64 * 4B): avoids KWin/nouveau wl_shm shearing */
#define MAX_WORKERS 16
#define MAX_CLIP_DEPTH 16

typedef struct {
  int x0, y0, x1, y1;
} ClipRect;

typedef struct {
  int cmd_idx;
  ClipRect clip;
  int tx0, ty0, tx1, ty1;
  int occl_x0, occl_y0, occl_x1, occl_y1;
} PreparedCmd;

static inline int cmd_coords_finite(const DrawCmd *c) {
  return isfinite(c->x) && isfinite(c->y) && isfinite(c->w) && isfinite(c->h) &&
         isfinite(c->radius) && isfinite(c->border_w);
}

static inline double now_ms(void) {
#ifdef _WIN32
  static LARGE_INTEGER freq = {0};
  if (freq.QuadPart == 0)
    QueryPerformanceFrequency(&freq);
  LARGE_INTEGER now;
  QueryPerformanceCounter(&now);
  return (double)now.QuadPart * 1000.0 / (double)freq.QuadPart;
#else
  struct timespec ts;
  clock_gettime(CLOCK_MONOTONIC, &ts);
  return (double)ts.tv_sec * 1000.0 + (double)ts.tv_nsec * 1e-6;
#endif
}

static inline uint32_t fnv1a_u32(uint32_t h, uint32_t v) { return (h ^ v) * 0x9E3779B1u; }

static inline uint32_t fast_div255(uint32_t x) {
  uint32_t t = x + 128u;
  return (t + (t >> 8)) >> 8;
}

static inline uint32_t blend_over_scalar(uint32_t dst, uint32_t src) {
  uint32_t sa = src >> 24;
  if (sa == 0)
    return dst;
  if (sa == 255)
    return src;
  uint32_t inv = 255u - sa;
  uint32_t sr = (src >> 16) & 0xFFu, sg = (src >> 8) & 0xFFu, sb = src & 0xFFu;
  uint32_t dr = (dst >> 16) & 0xFFu, dg = (dst >> 8) & 0xFFu, db = dst & 0xFFu;
  uint32_t or_ = fast_div255(sr * sa + dr * inv);
  uint32_t og = fast_div255(sg * sa + dg * inv);
  uint32_t ob = fast_div255(sb * sa + db * inv);
  return 0xFF000000u | (or_ << 16) | (og << 8) | ob;
}

static inline uint32_t blend_cov_scalar(uint32_t dst, uint32_t sr, uint32_t sg, uint32_t sb,
                                        uint32_t sa) {
  if (sa == 0)
    return dst;
  if (sa >= 255u)
    return 0xFF000000u | (sr << 16) | (sg << 8) | sb;
  uint32_t inv = 255u - sa;
  uint32_t dr = (dst >> 16) & 0xFFu, dg = (dst >> 8) & 0xFFu, db = dst & 0xFFu;
  uint32_t or_ = fast_div255(sr * sa + dr * inv);
  uint32_t og = fast_div255(sg * sa + dg * inv);
  uint32_t ob = fast_div255(sb * sa + db * inv);
  return 0xFF000000u | (or_ << 16) | (og << 8) | ob;
}

static inline void blend_span_solid(uint32_t *__restrict dst, int count, uint32_t src) {
  uint32_t sa = src >> 24;
  if (sa == 0 || count <= 0)
    return;
  if (sa == 255) {
    int i = 0;
#if defined(__AVX2__)
    __m256i vsrc = _mm256_set1_epi32((int)src);
    for (; i + 8 <= count; i += 8) {
      _mm256_storeu_si256((__m256i *)(dst + i), vsrc);
    }
#elif defined(__ARM_NEON) || defined(__aarch64__)
    uint32x4_t vsrc = vdupq_n_u32(src);
    for (; i + 4 <= count; i += 4) {
      vst1q_u32(dst + i, vsrc);
    }
#endif
    for (; i < count; i++)
      dst[i] = src;
    return;
  }

  int i = 0;
#if defined(__AVX2__)
  uint16_t inv = (uint16_t)(255 - sa);
  uint16_t sr = (uint16_t)(((src >> 16) & 0xFF) * sa);
  uint16_t sg = (uint16_t)(((src >> 8) & 0xFF) * sa);
  uint16_t sb = (uint16_t)((src & 0xFF) * sa);
  __m256i v_inv = _mm256_set1_epi16((short)inv);
  __m256i v_srb = _mm256_set1_epi32((int)(((uint32_t)sr << 16) | sb));
  __m256i v_sga = _mm256_set1_epi32((int)(((uint32_t)(255 * 255) << 16) | sg));
  __m256i v_mask = _mm256_set1_epi32(0x00FF00FF);
  __m256i v_bias = _mm256_set1_epi16(128);
  for (; i + 8 <= count; i += 8) {
    __m256i d = _mm256_loadu_si256((const __m256i *)(dst + i));
    __m256i drb = _mm256_and_si256(d, v_mask);
    __m256i dga = _mm256_and_si256(_mm256_srli_epi16(d, 8), v_mask);
    __m256i orb = _mm256_add_epi16(_mm256_mullo_epi16(drb, v_inv), v_srb);
    __m256i oga = _mm256_add_epi16(_mm256_mullo_epi16(dga, v_inv), v_sga);
    orb = _mm256_srli_epi16(
        _mm256_add_epi16(_mm256_add_epi16(orb, v_bias), _mm256_srli_epi16(orb, 8)), 8);
    oga = _mm256_srli_epi16(
        _mm256_add_epi16(_mm256_add_epi16(oga, v_bias), _mm256_srli_epi16(oga, 8)), 8);
    __m256i out = _mm256_or_si256(orb, _mm256_slli_epi16(oga, 8));
    out = _mm256_or_si256(out, _mm256_set1_epi32((int)0xFF000000u));
    _mm256_storeu_si256((__m256i *)(dst + i), out);
  }
#elif defined(__ARM_NEON) || defined(__aarch64__)
  uint8x8_t v_sa = vdup_n_u8((uint8_t)sa);
  uint8x8_t v_inv = vdup_n_u8((uint8_t)(255 - sa));
  uint8x8_t v_sr = vdup_n_u8((uint8_t)((src >> 16) & 0xFF));
  uint8x8_t v_sg = vdup_n_u8((uint8_t)((src >> 8) & 0xFF));
  uint8x8_t v_sb = vdup_n_u8((uint8_t)(src & 0xFF));
  uint16x8_t sr_a = vmull_u8(v_sr, v_sa);
  uint16x8_t sg_a = vmull_u8(v_sg, v_sa);
  uint16x8_t sb_a = vmull_u8(v_sb, v_sa);
  uint16x8_t bias = vdupq_n_u16(128);
  for (; i + 8 <= count; i += 8) {
    uint8x8x4_t d = vld4_u8((const uint8_t *)(dst + i));
    uint16x8_t ob = vmlal_u8(sb_a, d.val[0], v_inv);
    uint16x8_t og = vmlal_u8(sg_a, d.val[1], v_inv);
    uint16x8_t or_ = vmlal_u8(sr_a, d.val[2], v_inv);
    ob = vaddq_u16(vaddq_u16(ob, bias), vshrq_n_u16(ob, 8));
    og = vaddq_u16(vaddq_u16(og, bias), vshrq_n_u16(og, 8));
    or_ = vaddq_u16(vaddq_u16(or_, bias), vshrq_n_u16(or_, 8));
    uint8x8x4_t o;
    o.val[0] = vshrn_n_u16(ob, 8);
    o.val[1] = vshrn_n_u16(og, 8);
    o.val[2] = vshrn_n_u16(or_, 8);
    o.val[3] = vdup_n_u8(255);
    vst4_u8((uint8_t *)(dst + i), o);
  }
#endif
  for (; i < count; i++) {
    dst[i] = blend_over_scalar(dst[i], src);
  }
}

static inline uint32_t lerp_color(uint32_t c1, uint32_t c2, float t) {
  if (c2 == 0 || c1 == c2)
    return c1;
  if (t <= 0.0f)
    return c1;
  if (t >= 1.0f)
    return c2;
  uint32_t a1 = (c1 >> 24) & 0xFF, r1 = (c1 >> 16) & 0xFF, g1 = (c1 >> 8) & 0xFF, b1 = c1 & 0xFF;
  uint32_t a2 = (c2 >> 24) & 0xFF, r2 = (c2 >> 16) & 0xFF, g2 = (c2 >> 8) & 0xFF, b2 = c2 & 0xFF;
  uint32_t a = (uint32_t)(a1 + (float)((int)a2 - (int)a1) * t);
  uint32_t r = (uint32_t)(r1 + (float)((int)r2 - (int)r1) * t);
  uint32_t g = (uint32_t)(g1 + (float)((int)g2 - (int)g1) * t);
  uint32_t b = (uint32_t)(b1 + (float)((int)b2 - (int)b1) * t);
  return (a << 24) | (r << 16) | (g << 8) | b;
}

static inline void rasterize_sdf_span(uint32_t *__restrict row_ptr, int x0, int x1, float cx,
                                      float fy, float bx, float by, float rad, float border_w,
                                      uint32_t fill, uint32_t border_color) {
  int x = x0;
  float qy = fabsf(fy) - by + rad;
  float my = qy > 0.0f ? qy : 0.0f;
  float my2 = my * my;
  float bx_r = bx - rad;
  int has_bdr = (border_w > 0.0f);
  float neg_bw = -border_w;
  uint32_t fill_a = fill >> 24;
  uint32_t fill_rgb = fill & 0x00FFFFFFu;
  uint32_t bdr_a = border_color >> 24;
  uint32_t bdr_rgb = border_color & 0x00FFFFFFu;

#if defined(__AVX2__)
  if (x + 8 <= x1) {
    __m256 v_cx = _mm256_set1_ps(cx - 0.5f);
    __m256 v_off = _mm256_setr_ps(0.0f, 1.0f, 2.0f, 3.0f, 4.0f, 5.0f, 6.0f, 7.0f);
    __m256 v_abs = _mm256_castsi256_ps(_mm256_set1_epi32(0x7FFFFFFF));
    __m256 v_bx_r = _mm256_set1_ps(bx_r);
    __m256 v_qy = _mm256_set1_ps(qy);
    __m256 v_my2 = _mm256_set1_ps(my2);
    __m256 v_rad = _mm256_set1_ps(rad);
    __m256 v_zero = _mm256_setzero_ps();
    __m256 v_half = _mm256_set1_ps(0.5f);
    __m256 v_nhalf = _mm256_set1_ps(-0.5f);
    __m256 v_nbw = _mm256_set1_ps(neg_bw);
    for (; x + 8 <= x1; x += 8) {
      __m256 v_px = _mm256_sub_ps(_mm256_add_ps(_mm256_set1_ps((float)x), v_off), v_cx);
      __m256 v_qx = _mm256_sub_ps(_mm256_and_ps(v_px, v_abs), v_bx_r);
      __m256 v_mx = _mm256_max_ps(v_qx, v_zero);
      __m256 v_m2 = _mm256_min_ps(_mm256_max_ps(v_qx, v_qy), v_zero);
      __m256 v_d = _mm256_sub_ps(
          _mm256_add_ps(_mm256_sqrt_ps(_mm256_add_ps(_mm256_mul_ps(v_mx, v_mx), v_my2)), v_m2),
          v_rad);
      if (_mm256_movemask_ps(_mm256_cmp_ps(v_d, v_half, _CMP_GT_OQ)) == 0xFF)
        continue;
      __m256 v_in = _mm256_cmp_ps(v_d, v_nhalf, _CMP_LT_OQ);
      if (has_bdr)
        v_in = _mm256_and_ps(v_in, _mm256_cmp_ps(v_d, v_nbw, _CMP_LE_OQ));
      if (_mm256_movemask_ps(v_in) == 0xFF) {
        blend_span_solid(row_ptr + x, 8, fill);
        continue;
      }
      float ds[8];
      _mm256_storeu_ps(ds, v_d);
      for (int k = 0; k < 8; k++) {
        float d = ds[k];
        if (d > 0.5f)
          continue;
        float cov = d < -0.5f ? 1.0f : (0.5f - d);
        int is_b = has_bdr && d > neg_bw;
        uint32_t a = (uint32_t)((float)(is_b ? bdr_a : fill_a) * cov);
        uint32_t rgb = is_b ? bdr_rgb : fill_rgb;
        row_ptr[x + k] = blend_over_scalar(row_ptr[x + k], (a << 24) | rgb);
      }
    }
  }
#elif defined(__ARM_NEON) && defined(__aarch64__)
  if (x + 4 <= x1) {
    float32x4_t v_cx = vdupq_n_f32(cx - 0.5f);
    static const float offs[4] = {0.0f, 1.0f, 2.0f, 3.0f};
    float32x4_t v_off = vld1q_f32(offs);
    float32x4_t v_bx_r = vdupq_n_f32(bx_r);
    float32x4_t v_qy = vdupq_n_f32(qy);
    float32x4_t v_my2 = vdupq_n_f32(my2);
    float32x4_t v_rad = vdupq_n_f32(rad);
    float32x4_t v_zero = vdupq_n_f32(0.0f);
    float32x4_t v_half = vdupq_n_f32(0.5f);
    float32x4_t v_nhalf = vdupq_n_f32(-0.5f);
    float32x4_t v_nbw = vdupq_n_f32(neg_bw);
    for (; x + 4 <= x1; x += 4) {
      float32x4_t v_px = vsubq_f32(vaddq_f32(vdupq_n_f32((float)x), v_off), v_cx);
      float32x4_t v_qx = vsubq_f32(vabsq_f32(v_px), v_bx_r);
      float32x4_t v_mx = vmaxq_f32(v_qx, v_zero);
      float32x4_t v_m2 = vminq_f32(vmaxq_f32(v_qx, v_qy), v_zero);
      float32x4_t v_d = vsubq_f32(vaddq_f32(vsqrtq_f32(vmlaq_f32(v_my2, v_mx, v_mx)), v_m2), v_rad);
      if (vminvq_u32(vcgtq_f32(v_d, v_half)) != 0)
        continue;
      uint32x4_t v_in = vcltq_f32(v_d, v_nhalf);
      if (has_bdr)
        v_in = vandq_u32(v_in, vcleq_f32(v_d, v_nbw));
      if (vminvq_u32(v_in) != 0) {
        blend_span_solid(row_ptr + x, 4, fill);
        continue;
      }
      float ds[4];
      vst1q_f32(ds, v_d);
      for (int k = 0; k < 4; k++) {
        float d = ds[k];
        if (d > 0.5f)
          continue;
        float cov = d < -0.5f ? 1.0f : (0.5f - d);
        int is_b = has_bdr && d > neg_bw;
        uint32_t a = (uint32_t)((float)(is_b ? bdr_a : fill_a) * cov);
        uint32_t rgb = is_b ? bdr_rgb : fill_rgb;
        row_ptr[x + k] = blend_over_scalar(row_ptr[x + k], (a << 24) | rgb);
      }
    }
  }
#endif
  for (; x < x1; x++) {
    float qx = fabsf((float)x + 0.5f - cx) - bx_r;
    float mx = qx > 0.0f ? qx : 0.0f;
    float m2 = qx > qy ? qx : qy;
    float d = sqrtf(mx * mx + my2) + (m2 < 0.0f ? m2 : 0.0f) - rad;
    if (d > 0.5f)
      continue;
    float cov = d < -0.5f ? 1.0f : (0.5f - d);
    int is_b = has_bdr && d > neg_bw;
    uint32_t a = (uint32_t)((float)(is_b ? bdr_a : fill_a) * cov);
    uint32_t rgb = is_b ? bdr_rgb : fill_rgb;
    row_ptr[x] = blend_over_scalar(row_ptr[x], (a << 24) | rgb);
  }
}

static inline ClipRect clip_intersect(ClipRect a, ClipRect b) {
  ClipRect r;
  r.x0 = a.x0 > b.x0 ? a.x0 : b.x0;
  r.y0 = a.y0 > b.y0 ? a.y0 : b.y0;
  r.x1 = a.x1 < b.x1 ? a.x1 : b.x1;
  r.y1 = a.y1 < b.y1 ? a.y1 : b.y1;
  return r;
}

static void rasterize_tile(uint32_t *fb, int stride_px, int fb_w, int fb_h, int tx0, int ty0,
                           int tx1, int ty1, const DrawCmd *cmds, const PreparedCmd *prep_cmds,
                           const int *tile_bin, int bin_count, const uint8_t *text_buf,
                           int text_len, const ShapedRun *const *runs, const uint8_t *atlas,
                           int atlas_w, const uint32_t *glass_snap, int glass_snap_y0,
                           int glass_snap_y1, int phase_mode, int glass_split) {
  if (tx1 > fb_w)
    tx1 = fb_w;
  if (ty1 > fb_h)
    ty1 = fb_h;
  ClipRect tile_clip = {tx0, ty0, tx1, ty1};

  for (int bi = 0; bi < bin_count; bi++) {
    int p = tile_bin[bi];
    if (phase_mode == 1 && p >= glass_split)
      break;
    if (phase_mode == 2 && p < glass_split)
      continue;
    const PreparedCmd *pc = &prep_cmds[p];
    int i = pc->cmd_idx;
    const DrawCmd *c = &cmds[i];

    ClipRect active = clip_intersect(tile_clip, pc->clip);
    if (active.x0 >= active.x1 || active.y0 >= active.y1)
      continue;

    if (c->kind == UI_CMD_TEXT || c->kind == UI_CMD_TEXT_SDF) {
      const ShapedRun *run = runs ? runs[i] : NULL;
      if (run && atlas) {
        int base_x = (int)roundf(c->x);
        int base_y = (int)roundf(c->y + run->ascent);
        if (base_x + (int)ceilf(run->width) + 4 <= active.x0 || base_x - 4 >= active.x1 ||
            (int)floorf(c->y) - 4 >= active.y1 || (int)ceilf(c->y + run->height) + 6 <= active.y0) {
          continue;
        }
        uint32_t ca = (c->color >> 24) & 0xFF;
        uint32_t cr = (c->color >> 16) & 0xFF;
        uint32_t cg = (c->color >> 8) & 0xFF;
        uint32_t cb = c->color & 0xFF;
        if (ca == 0)
          continue;

        int pen_x = base_x;
        int mono = run->monotonic;
        for (int gi = 0; gi < run->count; gi++) {
          if (mono && pen_x - 4 >= active.x1)
            break;
          const ShapedGlyph *sg = &run->glyphs[gi];
          int bw = sg->g.bw;
          int bh = sg->g.bh;
          if (bw > 0 && bh > 0) {
            int gx0 = pen_x + sg->x_off + sg->g.left;
            int gy0 = base_y - sg->y_off - sg->g.top;
            int gx1 = gx0 + bw;
            int gy1 = gy0 + bh;
            if (gx1 > active.x0 && gx0 < active.x1 && gy1 > active.y0 && gy0 < active.y1) {
              int x0 = gx0 < active.x0 ? active.x0 : gx0;
              int y0 = gy0 < active.y0 ? active.y0 : gy0;
              int x1 = gx1 > active.x1 ? active.x1 : gx1;
              int y1 = gy1 > active.y1 ? active.y1 : gy1;
              int ax = sg->g.ax;
              int ay = sg->g.ay;
              if (ca == 255u) {
                uint32_t opaque_col = 0xFF000000u | (cr << 16) | (cg << 8) | cb;
#if defined(__AVX2__)
                __m256i v_srb256 = _mm256_set1_epi32((int)((cr << 16) | cb));
                __m256i v_sg256 = _mm256_set1_epi32((int)cg);
                __m256i v_255_256 = _mm256_set1_epi16(255);
                __m256i v_bias256 = _mm256_set1_epi16(128);
                __m256i v_rbmask256 = _mm256_set1_epi32(0x00FF00FF);
                __m256i v_gmask256 = _mm256_set1_epi32(0x000000FF);
                __m256i v_alpha256 = _mm256_set1_epi32((int)0xFF000000u);
                __m256i v_op256 = _mm256_set1_epi32((int)opaque_col);
                __m128i v_srb128 = _mm256_castsi256_si128(v_srb256);
                __m128i v_sg128 = _mm256_castsi256_si128(v_sg256);
                __m128i v_255_128 = _mm256_castsi256_si128(v_255_256);
                __m128i v_bias128 = _mm256_castsi256_si128(v_bias256);
                __m128i v_rbmask128 = _mm256_castsi256_si128(v_rbmask256);
                __m128i v_gmask128 = _mm256_castsi256_si128(v_gmask256);
                __m128i v_alpha128 = _mm256_castsi256_si128(v_alpha256);
                __m128i v_op128 = _mm256_castsi256_si128(v_op256);
#elif defined(__SSE2__)
                __m128i v_srb128 = _mm_set1_epi32((int)((cr << 16) | cb));
                __m128i v_sg128 = _mm_set1_epi32((int)cg);
                __m128i v_255_128 = _mm_set1_epi16(255);
                __m128i v_bias128 = _mm_set1_epi16(128);
                __m128i v_rbmask128 = _mm_set1_epi32(0x00FF00FF);
                __m128i v_gmask128 = _mm_set1_epi32(0x000000FF);
                __m128i v_alpha128 = _mm_set1_epi32((int)0xFF000000u);
                __m128i v_op128 = _mm_set1_epi32((int)opaque_col);
#endif
                for (int py = y0; py < y1; py++) {
                  const uint8_t *__restrict arow =
                      atlas + (size_t)(ay + (py - gy0)) * (size_t)atlas_w + ax;
                  uint32_t *__restrict drow = fb + py * stride_px;
                  int px = x0;
#if defined(__AVX2__)
                  for (; px + 8 <= x1; px += 8) {
                    uint64_t cov8;
                    memcpy(&cov8, arow + (px - gx0), 8);
                    if (cov8 == 0)
                      continue;
                    if (cov8 == 0xFFFFFFFFFFFFFFFFULL) {
                      _mm256_storeu_si256((__m256i *)(drow + px), v_op256);
                      continue;
                    }
                    __m128i c8 = _mm_cvtsi64_si128((long long)cov8);
                    __m256i v_sa = _mm256_cvtepu8_epi32(c8);
                    v_sa = _mm256_or_si256(v_sa, _mm256_slli_epi32(v_sa, 16));
                    __m256i v_inv = _mm256_sub_epi16(v_255_256, v_sa);
                    __m256i d = _mm256_loadu_si256((const __m256i *)(drow + px));
                    __m256i drb = _mm256_and_si256(d, v_rbmask256);
                    __m256i dg = _mm256_and_si256(_mm256_srli_epi32(d, 8), v_gmask256);
                    __m256i orb =
                        _mm256_add_epi16(_mm256_add_epi16(_mm256_mullo_epi16(v_srb256, v_sa),
                                                          _mm256_mullo_epi16(drb, v_inv)),
                                         v_bias256);
                    orb = _mm256_srli_epi16(_mm256_add_epi16(orb, _mm256_srli_epi16(orb, 8)), 8);
                    __m256i og =
                        _mm256_add_epi16(_mm256_add_epi16(_mm256_mullo_epi16(v_sg256, v_sa),
                                                          _mm256_mullo_epi16(dg, v_inv)),
                                         v_bias256);
                    og = _mm256_srli_epi16(_mm256_add_epi16(og, _mm256_srli_epi16(og, 8)), 8);
                    __m256i out =
                        _mm256_or_si256(v_alpha256, _mm256_or_si256(orb, _mm256_slli_epi32(og, 8)));
                    _mm256_storeu_si256((__m256i *)(drow + px), out);
                  }
#endif
#if defined(__AVX2__) || defined(__SSE2__)
                  for (; px + 4 <= x1; px += 4) {
                    uint32_t cov4;
                    memcpy(&cov4, arow + (px - gx0), 4);
                    if (cov4 == 0)
                      continue;
                    if (cov4 == 0xFFFFFFFFu) {
                      _mm_storeu_si128((__m128i *)(drow + px), v_op128);
                      continue;
                    }
                    __m128i c4 = _mm_cvtsi32_si128((int)cov4);
                    c4 = _mm_unpacklo_epi8(c4, _mm_setzero_si128());
                    __m128i v_sa = _mm_unpacklo_epi16(c4, _mm_setzero_si128());
                    v_sa = _mm_or_si128(v_sa, _mm_slli_epi32(v_sa, 16));
                    __m128i v_inv = _mm_sub_epi16(v_255_128, v_sa);
                    __m128i d = _mm_loadu_si128((const __m128i *)(drow + px));
                    __m128i drb = _mm_and_si128(d, v_rbmask128);
                    __m128i dg = _mm_and_si128(_mm_srli_epi32(d, 8), v_gmask128);
                    __m128i orb = _mm_add_epi16(
                        _mm_add_epi16(_mm_mullo_epi16(v_srb128, v_sa), _mm_mullo_epi16(drb, v_inv)),
                        v_bias128);
                    orb = _mm_srli_epi16(_mm_add_epi16(orb, _mm_srli_epi16(orb, 8)), 8);
                    __m128i og = _mm_add_epi16(
                        _mm_add_epi16(_mm_mullo_epi16(v_sg128, v_sa), _mm_mullo_epi16(dg, v_inv)),
                        v_bias128);
                    og = _mm_srli_epi16(_mm_add_epi16(og, _mm_srli_epi16(og, 8)), 8);
                    __m128i out =
                        _mm_or_si128(v_alpha128, _mm_or_si128(orb, _mm_slli_epi32(og, 8)));
                    _mm_storeu_si128((__m128i *)(drow + px), out);
                  }
#elif defined(__ARM_NEON) || defined(__aarch64__)
                  uint8x8_t v_sr = vdup_n_u8((uint8_t)cr);
                  uint8x8_t v_sg = vdup_n_u8((uint8_t)cg);
                  uint8x8_t v_sb = vdup_n_u8((uint8_t)cb);
                  uint8x8_t v_255 = vdup_n_u8(255);
                  uint16x8_t v_128 = vdupq_n_u16(128);
                  uint8x8_t v_ff = vdup_n_u8(255);
                  for (; px + 8 <= x1; px += 8) {
                    uint64_t cov8;
                    memcpy(&cov8, arow + (px - gx0), 8);
                    if (cov8 == 0)
                      continue;
                    uint8x8_t v_sa = vld1_u8(arow + (px - gx0));
                    uint8x8_t v_inv = vsub_u8(v_255, v_sa);
                    uint8x8x4_t d = vld4_u8((const uint8_t *)(drow + px));
                    uint16x8_t ob =
                        vaddq_u16(vmlal_u8(vmull_u8(v_sb, v_sa), d.val[0], v_inv), v_128);
                    uint16x8_t og =
                        vaddq_u16(vmlal_u8(vmull_u8(v_sg, v_sa), d.val[1], v_inv), v_128);
                    uint16x8_t or_ =
                        vaddq_u16(vmlal_u8(vmull_u8(v_sr, v_sa), d.val[2], v_inv), v_128);
                    ob = vaddq_u16(ob, vshrq_n_u16(ob, 8));
                    og = vaddq_u16(og, vshrq_n_u16(og, 8));
                    or_ = vaddq_u16(or_, vshrq_n_u16(or_, 8));
                    uint8x8x4_t o;
                    o.val[0] = vshrn_n_u16(ob, 8);
                    o.val[1] = vshrn_n_u16(og, 8);
                    o.val[2] = vshrn_n_u16(or_, 8);
                    o.val[3] = v_ff;
                    vst4_u8((uint8_t *)(drow + px), o);
                  }
#endif
                  for (; px < x1; px++) {
                    uint32_t cov = arow[px - gx0];
                    if (!cov)
                      continue;
                    drow[px] = blend_cov_scalar(drow[px], cr, cg, cb, cov);
                  }
                }
              } else {
                for (int py = y0; py < y1; py++) {
                  const uint8_t *__restrict arow =
                      atlas + (size_t)(ay + (py - gy0)) * (size_t)atlas_w + ax;
                  uint32_t *__restrict drow = fb + py * stride_px;
                  for (int px = x0; px < x1; px++) {
                    uint32_t cov = arow[px - gx0];
                    if (!cov)
                      continue;
                    uint32_t alpha = fast_div255(ca * cov);
                    drow[px] = blend_cov_scalar(drow[px], cr, cg, cb, alpha);
                  }
                }
              }
            }
          }
          pen_x += sg->x_adv;
        }
        continue;
      }

      /* Built-in 8x8 ASCII fallback */
      int scale = (int)roundf(c->w) / 8;
      if (scale < 1)
        scale = 1;
      int len = (int)c->border_color;
      int off = (int)c->color2;
      if (off < 0 || len <= 0 || off > text_len || len > text_len - off)
        continue;
      int gx0 = (int)c->x;
      int gy0 = (int)c->y;
      int adv = 8 * scale;
      if (gx0 + len * adv <= active.x0 || gx0 >= active.x1 || gy0 + adv <= active.y0 ||
          gy0 >= active.y1)
        continue;

      int first_ch = (active.x0 - gx0) / adv;
      if (first_ch < 0)
        first_ch = 0;
      int last_ch = (active.x1 - gx0 + adv - 1) / adv;
      if (last_ch > len)
        last_ch = len;

      for (int ci = first_ch; ci < last_ch; ci++) {
        uint8_t ch = text_buf[off + ci];
        if (ch < 32 || ch > 126)
          ch = '?';
        const uint8_t *glyph = FONT8X8_ASCII[ch - 32];
        int cx = gx0 + ci * adv;
        for (int row = 0; row < 8; row++) {
          uint8_t bits = glyph[row];
          if (!bits)
            continue;
          int py0 = gy0 + row * scale;
          int py1 = py0 + scale;
          if (py1 <= active.y0 || py0 >= active.y1)
            continue;
          if (py0 < active.y0)
            py0 = active.y0;
          if (py1 > active.y1)
            py1 = active.y1;
          for (int col = 0; col < 8; col++) {
            if (!(bits & (0x80u >> col)))
              continue;
            int px0 = cx + col * scale;
            int px1 = px0 + scale;
            if (px1 <= active.x0 || px0 >= active.x1)
              continue;
            if (px0 < active.x0)
              px0 = active.x0;
            if (px1 > active.x1)
              px1 = active.x1;
            int span = px1 - px0;
            for (int py = py0; py < py1; py++) {
              blend_span_solid(fb + py * stride_px + px0, span, c->color);
            }
          }
        }
      }
      continue;
    }

    if (c->kind == UI_CMD_IMAGE) {
      const UITexture *tex = ui_texture_get(c->color2);
      if (!tex || c->w <= 0.5f || c->h <= 0.5f)
        continue;
      int rx0 = (int)floorf(c->x);
      int ry0 = (int)floorf(c->y);
      int rx1 = (int)ceilf(c->x + c->w);
      int ry1 = (int)ceilf(c->y + c->h);
      if (rx1 <= active.x0 || rx0 >= active.x1 || ry1 <= active.y0 || ry0 >= active.y1)
        continue;
      if (rx0 < active.x0)
        rx0 = active.x0;
      if (ry0 < active.y0)
        ry0 = active.y0;
      if (rx1 > active.x1)
        rx1 = active.x1;
      if (ry1 > active.y1)
        ry1 = active.y1;

      uint32_t tc = c->color ? c->color : 0xFFFFFFFFu;
      uint32_t tint_r = (tc >> 16) & 0xFFu;
      uint32_t tint_g = (tc >> 8) & 0xFFu;
      uint32_t tint_b = tc & 0xFFu;
      int has_rgb_tint = (tint_r != 255u || tint_g != 255u || tint_b != 255u);
      float tint_a = (float)((tc >> 24) & 0xFFu) / 255.0f;
      float cx = c->x + c->w * 0.5f;
      float cy = c->y + c->h * 0.5f;
      float bx = c->w * 0.5f;
      float by = c->h * 0.5f;
      float rad = c->radius;
      if (rad > bx)
        rad = bx;
      if (rad > by)
        rad = by;

      float scale_x = (float)tex->w / c->w;
      float scale_y = (float)tex->h / c->h;

      for (int y = ry0; y < ry1; y++) {
        float fy = ((float)y + 0.5f - c->y) * scale_y - 0.5f;
        if (fy < 0.0f)
          fy = 0.0f;
        if (fy > (float)(tex->h - 1))
          fy = (float)(tex->h - 1);
        int ty0 = (int)fy;
        int ty1 = ty0 + 1 < tex->h ? ty0 + 1 : ty0;
        float wy = fy - (float)ty0;

        uint32_t *row_ptr = fb + y * stride_px;
        const uint8_t *trow0 = tex->rgba + (size_t)ty0 * (size_t)tex->w * 4u;
        const uint8_t *trow1 = tex->rgba + (size_t)ty1 * (size_t)tex->w * 4u;

        for (int x = rx0; x < rx1; x++) {
          float mask = tint_a;
          if (rad > 0.5f) {
            float dx = fabsf((float)x + 0.5f - cx) - (bx - rad);
            float dy = fabsf((float)y + 0.5f - cy) - (by - rad);
            float ox = dx > 0.0f ? dx : 0.0f;
            float oy = dy > 0.0f ? dy : 0.0f;
            float dist = sqrtf(ox * ox + oy * oy) +
                         (dx > dy ? (dx < 0.0f ? dx : 0.0f) : (dy < 0.0f ? dy : 0.0f)) - rad;
            float cov = 0.5f - dist;
            if (cov <= 0.0f)
              continue;
            if (cov < 1.0f)
              mask *= cov;
          }

          float fx = ((float)x + 0.5f - c->x) * scale_x - 0.5f;
          if (fx < 0.0f)
            fx = 0.0f;
          if (fx > (float)(tex->w - 1))
            fx = (float)(tex->w - 1);
          int tx0 = (int)fx;
          int tx1 = tx0 + 1 < tex->w ? tx0 + 1 : tx0;
          float wx = fx - (float)tx0;

          const uint8_t *p00 = trow0 + tx0 * 4;
          const uint8_t *p10 = trow0 + tx1 * 4;
          const uint8_t *p01 = trow1 + tx0 * 4;
          const uint8_t *p11 = trow1 + tx1 * 4;

          float w00 = (1.0f - wx) * (1.0f - wy);
          float w10 = wx * (1.0f - wy);
          float w01 = (1.0f - wx) * wy;
          float w11 = wx * wy;

          uint32_t sr =
              (uint32_t)(p00[0] * w00 + p10[0] * w10 + p01[0] * w01 + p11[0] * w11 + 0.5f);
          uint32_t sg =
              (uint32_t)(p00[1] * w00 + p10[1] * w10 + p01[1] * w01 + p11[1] * w11 + 0.5f);
          uint32_t sb =
              (uint32_t)(p00[2] * w00 + p10[2] * w10 + p01[2] * w01 + p11[2] * w11 + 0.5f);
          uint32_t sa =
              (uint32_t)((p00[3] * w00 + p10[3] * w10 + p01[3] * w01 + p11[3] * w11) * mask + 0.5f);
          if (has_rgb_tint) {
            sr = fast_div255(sr * tint_r);
            sg = fast_div255(sg * tint_g);
            sb = fast_div255(sb * tint_b);
          }
          if (sa == 0)
            continue;
          if (sa >= 255) {
            row_ptr[x] = 0xFF000000u | (sr << 16) | (sg << 8) | sb;
          } else {
            uint32_t dst = row_ptr[x];
            uint32_t dr = (dst >> 16) & 0xFF;
            uint32_t dg = (dst >> 8) & 0xFF;
            uint32_t db = dst & 0xFF;
            uint32_t ia = 255u - sa;
            uint32_t or_ = fast_div255(sr * sa + dr * ia);
            uint32_t og_ = fast_div255(sg * sa + dg * ia);
            uint32_t ob_ = fast_div255(sb * sa + db * ia);
            row_ptr[x] = 0xFF000000u | (or_ << 16) | (og_ << 8) | ob_;
          }
        }
      }
      continue;
    }

    if (c->kind == UI_CMD_LINE) {
      float x0 = c->x, y0 = c->y, x1 = c->w, y1 = c->h;
      float half_w = (c->border_w > 0.25f ? c->border_w : 1.0f) * 0.5f;
      float pad = half_w + 1.5f;
      int rx0 = (int)floorf((x0 < x1 ? x0 : x1) - pad);
      int ry0 = (int)floorf((y0 < y1 ? y0 : y1) - pad);
      int rx1 = (int)ceilf((x0 > x1 ? x0 : x1) + pad);
      int ry1 = (int)ceilf((y0 > y1 ? y0 : y1) + pad);
      if (rx1 <= active.x0 || rx0 >= active.x1 || ry1 <= active.y0 || ry0 >= active.y1)
        continue;
      if (rx0 < active.x0)
        rx0 = active.x0;
      if (ry0 < active.y0)
        ry0 = active.y0;
      if (rx1 > active.x1)
        rx1 = active.x1;
      if (ry1 > active.y1)
        ry1 = active.y1;

      float bax = x1 - x0, bay = y1 - y0;
      float denom = bax * bax + bay * bay;
      float inv_denom = denom > 1e-6f ? (1.0f / denom) : 0.0f;
      uint32_t col = c->color;
      uint32_t ca = (col >> 24) & 0xFFu;
      uint32_t sr = (col >> 16) & 0xFFu;
      uint32_t sg = (col >> 8) & 0xFFu;
      uint32_t sb = col & 0xFFu;
      if (ca == 0)
        continue;

      float max_r = half_w + 0.85f;
      float max_r2 = max_r * max_r;
      int use_slope = (fabsf(bay) > 1e-4f);
      float slope = use_slope ? (bax / bay) : 0.0f;
      float hx = use_slope ? (max_r * sqrtf(1.0f + slope * slope) + 1.0f) : 0.0f;
      for (int py = ry0; py < ry1; py++) {
        uint32_t *row_ptr = fb + py * stride_px;
        float fy = (float)py + 0.5f;
        float pay = fy - y0;
        int lx0 = rx0, lx1 = rx1;
        if (use_slope) {
          float xc = x0 + pay * slope;
          int s0 = (int)floorf(xc - hx);
          int s1 = (int)ceilf(xc + hx);
          if (s0 > lx0)
            lx0 = s0;
          if (s1 < lx1)
            lx1 = s1;
          if (lx0 >= lx1)
            continue;
        }
        for (int px = lx0; px < lx1; px++) {
          float fx = (float)px + 0.5f;
          float pax = fx - x0;
          float t = (pax * bax + pay * bay) * inv_denom;
          if (t < 0.0f)
            t = 0.0f;
          else if (t > 1.0f)
            t = 1.0f;
          float dx = pax - bax * t;
          float dy = pay - bay * t;
          float d2 = dx * dx + dy * dy;
          if (d2 >= max_r2)
            continue;
          float d = sqrtf(d2) - half_w;
          if (d >= 0.75f)
            continue;
          float cov = 1.0f;
          if (d > -0.75f) {
            float u = (d + 0.75f) / 1.5f;
            cov = 1.0f - (u * u * (3.0f - 2.0f * u));
          }
          uint32_t sa = (uint32_t)((float)ca * cov + 0.5f);
          if (sa == 0)
            continue;
          if (sa >= 255u) {
            row_ptr[px] = 0xFF000000u | (sr << 16) | (sg << 8) | sb;
          } else {
            uint32_t dst = row_ptr[px];
            uint32_t dr = (dst >> 16) & 0xFFu;
            uint32_t dg = (dst >> 8) & 0xFFu;
            uint32_t db = dst & 0xFFu;
            uint32_t ia = 255u - sa;
            uint32_t or_ = fast_div255(sr * sa + dr * ia);
            uint32_t og_ = fast_div255(sg * sa + dg * ia);
            uint32_t ob_ = fast_div255(sb * sa + db * ia);
            row_ptr[px] = 0xFF000000u | (or_ << 16) | (og_ << 8) | ob_;
          }
        }
      }
      continue;
    }

    if (c->kind == UI_CMD_SHADOW) {
      float blur = c->border_w > 1.0f ? c->border_w : 1.0f;
      float pad = ceilf(blur * 1.65f);
      int rx0 = (int)floorf(c->x - pad);
      int ry0 = (int)floorf(c->y - pad);
      int rx1 = (int)ceilf(c->x + c->w + pad);
      int ry1 = (int)ceilf(c->y + c->h + pad);
      if (rx1 <= active.x0 || rx0 >= active.x1 || ry1 <= active.y0 || ry0 >= active.y1)
        continue;
      if (rx0 < active.x0)
        rx0 = active.x0;
      if (ry0 < active.y0)
        ry0 = active.y0;
      if (rx1 > active.x1)
        rx1 = active.x1;
      if (ry1 > active.y1)
        ry1 = active.y1;
      uint32_t base_a = (c->color >> 24) & 0xFFu;
      uint32_t sr = (c->color >> 16) & 0xFFu;
      uint32_t sg = (c->color >> 8) & 0xFFu;
      uint32_t sb = c->color & 0xFFu;
      if (base_a == 0)
        continue;
      float cx = c->x + c->w * 0.5f, cy = c->y + c->h * 0.5f;
      float bx = c->w * 0.5f, by = c->h * 0.5f;
      float rad = c->radius;
      if (rad > bx)
        rad = bx;
      if (rad > by)
        rad = by;
      float bx_r = bx - rad;
      float by_r = by - rad;
      float e0 = -blur * 0.35f, e1 = blur * 1.45f;
      float inv_span = 1.0f / (e1 - e0);
      float f_base_a = (float)base_a;
      float in_lim_x = bx + e0;
      float in_lim_y = by + e0;
      float f_half_y = by_r < in_lim_y ? by_r : in_lim_y;
      int in_x0 = rx1, in_x1 = rx0;
      if (in_lim_x > 0.0f && f_half_y > 0.0f) {
        float sx0 = cx - in_lim_x;
        float sx1 = cx + in_lim_x;
        if (sx1 > sx0) {
          in_x0 = (int)ceilf(sx0);
          in_x1 = (int)floorf(sx1);
          if (in_x0 < rx0)
            in_x0 = rx0;
          if (in_x1 > rx1)
            in_x1 = rx1;
        }
      }
      float f_in_y0 = cy - f_half_y;
      float f_in_y1 = cy + f_half_y;
      for (int py = ry0; py < ry1; py++) {
        float fy_rel = ((float)py + 0.5f) - cy;
        float dy = fabsf(fy_rel) - by_r;
        float dy_pos = dy > 0.0f ? dy : 0.0f;
        float dy_pos2 = dy_pos * dy_pos;
        uint32_t *row_ptr = fb + py * stride_px;
        int solid_row =
            (in_x1 > in_x0 && ((float)py + 0.5f) >= f_in_y0 && ((float)py + 0.5f) <= f_in_y1);
        int seg_start = rx0;
        int seg_end = solid_row ? in_x0 : rx1;
        for (int seg = 0; seg < (solid_row ? 2 : 1); seg++) {
          int px = seg_start;
#if defined(__AVX2__)
          if (px + 8 <= seg_end) {
            __m256 v_cx = _mm256_set1_ps(cx - 0.5f);
            __m256 v_off = _mm256_setr_ps(0.0f, 1.0f, 2.0f, 3.0f, 4.0f, 5.0f, 6.0f, 7.0f);
            __m256 v_abs = _mm256_castsi256_ps(_mm256_set1_epi32(0x7FFFFFFF));
            __m256 v_bx_r = _mm256_set1_ps(bx_r);
            __m256 v_dy = _mm256_set1_ps(dy);
            __m256 v_dy2 = _mm256_set1_ps(dy_pos2);
            __m256 v_rad = _mm256_set1_ps(rad);
            __m256 v_e0 = _mm256_set1_ps(e0);
            __m256 v_e1 = _mm256_set1_ps(e1);
            __m256 v_inv_span = _mm256_set1_ps(inv_span);
            __m256 v_zero = _mm256_setzero_ps();
            __m256 v_one = _mm256_set1_ps(1.0f);
            __m256 v_two = _mm256_set1_ps(2.0f);
            __m256 v_three = _mm256_set1_ps(3.0f);
            __m256 v_ba = _mm256_set1_ps(f_base_a);
            __m256 v_half = _mm256_set1_ps(0.5f);
            for (; px + 8 <= seg_end; px += 8) {
              __m256 v_px = _mm256_sub_ps(_mm256_add_ps(_mm256_set1_ps((float)px), v_off), v_cx);
              __m256 v_dx = _mm256_sub_ps(_mm256_and_ps(v_px, v_abs), v_bx_r);
              __m256 v_dxp = _mm256_max_ps(v_dx, v_zero);
              __m256 v_m = _mm256_min_ps(_mm256_max_ps(v_dx, v_dy), v_zero);
              __m256 v_d = _mm256_sub_ps(
                  _mm256_add_ps(_mm256_sqrt_ps(_mm256_add_ps(_mm256_mul_ps(v_dxp, v_dxp), v_dy2)),
                                v_m),
                  v_rad);
              if (_mm256_movemask_ps(_mm256_cmp_ps(v_d, v_e1, _CMP_GE_OQ)) == 0xFF)
                continue;
              if (_mm256_movemask_ps(_mm256_cmp_ps(v_d, v_e0, _CMP_LE_OQ)) == 0xFF) {
                blend_span_solid(row_ptr + px, 8, c->color);
                continue;
              }
              __m256 v_t =
                  _mm256_max_ps(_mm256_mul_ps(_mm256_sub_ps(v_d, v_e0), v_inv_span), v_zero);
              v_t = _mm256_min_ps(v_t, v_one);
              __m256 v_a = _mm256_sub_ps(
                  v_one, _mm256_mul_ps(_mm256_mul_ps(v_t, v_t),
                                       _mm256_sub_ps(v_three, _mm256_mul_ps(v_two, v_t))));
              v_a = _mm256_mul_ps(v_a, v_a);
              __m256 v_sa = _mm256_add_ps(_mm256_mul_ps(v_a, v_ba), v_half);
              float sas[8];
              _mm256_storeu_ps(sas, v_sa);
              for (int k = 0; k < 8; k++) {
                uint32_t sa = (uint32_t)sas[k];
                if (sa == 0)
                  continue;
                uint32_t dst = row_ptr[px + k];
                uint32_t ia = 255u - sa;
                uint32_t or_ = fast_div255(sr * sa + ((dst >> 16) & 0xFFu) * ia);
                uint32_t og_ = fast_div255(sg * sa + ((dst >> 8) & 0xFFu) * ia);
                uint32_t ob_ = fast_div255(sb * sa + (dst & 0xFFu) * ia);
                row_ptr[px + k] = 0xFF000000u | (or_ << 16) | (og_ << 8) | ob_;
              }
            }
          }
#endif
          for (; px < seg_end; px++) {
            float dx = fabsf(((float)px + 0.5f) - cx) - bx_r;
            float dx_pos = dx > 0.0f ? dx : 0.0f;
            float m = dx > dy ? dx : dy;
            float d = sqrtf(dx_pos * dx_pos + dy_pos2) + (m < 0.0f ? m : 0.0f) - rad;
            if (d >= e1)
              continue;
            float t = (d - e0) * inv_span;
            if (t < 0.0f)
              t = 0.0f;
            float a = 1.0f - t * t * (3.0f - 2.0f * t);
            a = a * a;
            uint32_t sa = (uint32_t)(a * f_base_a + 0.5f);
            if (sa == 0)
              continue;
            uint32_t dst = row_ptr[px];
            uint32_t ia = 255u - sa;
            uint32_t or_ = fast_div255(sr * sa + ((dst >> 16) & 0xFFu) * ia);
            uint32_t og_ = fast_div255(sg * sa + ((dst >> 8) & 0xFFu) * ia);
            uint32_t ob_ = fast_div255(sb * sa + (dst & 0xFFu) * ia);
            row_ptr[px] = 0xFF000000u | (or_ << 16) | (og_ << 8) | ob_;
          }
          if (solid_row && seg == 0) {
            blend_span_solid(row_ptr + in_x0, in_x1 - in_x0, c->color);
            seg_start = in_x1;
            seg_end = rx1;
          }
        }
      }
      continue;
    }

    if (c->kind == UI_CMD_GLASS) {
      int rx0 = (int)floorf(c->x);
      int ry0 = (int)floorf(c->y);
      int rx1 = (int)ceilf(c->x + c->w);
      int ry1 = (int)ceilf(c->y + c->h);
      if (rx1 <= active.x0 || rx0 >= active.x1 || ry1 <= active.y0 || ry0 >= active.y1)
        continue;
      if (rx0 < active.x0)
        rx0 = active.x0;
      if (ry0 < active.y0)
        ry0 = active.y0;
      if (rx1 > active.x1)
        rx1 = active.x1;
      if (ry1 > active.y1)
        ry1 = active.y1;
      uint32_t ta = (c->color >> 24) & 0xFFu;
      uint32_t tr = (c->color >> 16) & 0xFFu;
      uint32_t tg = (c->color >> 8) & 0xFFu;
      uint32_t tb = c->color & 0xFFu;
      uint32_t shc = c->color2 ? c->color2 : 0x38FFFFFFu;
      uint32_t shr = (shc >> 16) & 0xFFu;
      uint32_t shg = (shc >> 8) & 0xFFu;
      uint32_t shb = shc & 0xFFu;
      uint32_t ba = (c->border_color >> 24) & 0xFFu;
      uint32_t br = (c->border_color >> 16) & 0xFFu;
      uint32_t bg = (c->border_color >> 8) & 0xFFu;
      uint32_t bb = c->border_color & 0xFFu;
      float cx = c->x + c->w * 0.5f, cy = c->y + c->h * 0.5f;
      float bx = c->w * 0.5f, by = c->h * 0.5f;
      float rad = c->radius;
      if (rad > bx)
        rad = bx;
      if (rad > by)
        rad = by;
      float bw = c->border_w;
      float inv_w = c->w > 1.0f ? 1.0f / c->w : 0.0f;
      float inv_h = c->h > 1.0f ? 1.0f / c->h : 0.0f;
      float bx_r = bx - rad;
      float by_r = by - rad;
      float inset = bw + 0.5f;
      int in_y0 = (int)ceilf(c->y + rad + inset);
      int in_y1 = (int)floorf(c->y + c->h - rad - inset);
      int in_x0 = (int)ceilf(c->x + inset);
      int in_x1 = (int)floorf(c->x + c->w - inset);
      if (in_x0 < rx0)
        in_x0 = rx0;
      if (in_x1 > rx1)
        in_x1 = rx1;
      int use_snap = (glass_snap != NULL && glass_snap_y1 > glass_snap_y0);
      for (int py = ry0; py < ry1; py++) {
        float ly = ((float)py + 0.5f) - c->y;
        float uv_y = ly * inv_h;
        float top_rim = expf(-(ly > 0.0f ? ly : 0.0f) * 0.12f) * 0.18f;
        float dy = fabsf(((float)py + 0.5f) - cy) - by_r;
        float dy_pos = dy > 0.0f ? dy : 0.0f;
        float dy_pos2 = dy_pos * dy_pos;
        uint32_t *row_ptr = fb + py * stride_px;
        const uint32_t *src_c;
        const uint32_t *src_u;
        const uint32_t *src_d;
        if (use_snap) {
          int sy = py;
          if (sy < glass_snap_y0)
            sy = glass_snap_y0;
          if (sy >= glass_snap_y1)
            sy = glass_snap_y1 - 1;
          int sy_u = sy - 2;
          if (sy_u < glass_snap_y0)
            sy_u = glass_snap_y0;
          int sy_d = sy + 2;
          if (sy_d >= glass_snap_y1)
            sy_d = glass_snap_y1 - 1;
          src_c = glass_snap + (size_t)(sy - glass_snap_y0) * (size_t)stride_px;
          src_u = glass_snap + (size_t)(sy_u - glass_snap_y0) * (size_t)stride_px;
          src_d = glass_snap + (size_t)(sy_d - glass_snap_y0) * (size_t)stride_px;
        } else {
          int py_u = py - 2 >= 0 ? py - 2 : 0;
          int py_d = py + 2 < fb_h ? py + 2 : fb_h - 1;
          src_c = row_ptr;
          src_u = fb + py_u * stride_px;
          src_d = fb + py_d * stride_px;
        }
        int interior_row = (py >= in_y0 && py < in_y1 && in_x1 > in_x0);
        for (int px = rx0; px < rx1; px++) {
          int is_interior = (interior_row && px >= in_x0 && px < in_x1);
          float d = -100.0f;
          float aa = 1.0f;
          if (!is_interior) {
            float dx = fabsf(((float)px + 0.5f) - cx) - bx_r;
            float dx_pos = dx > 0.0f ? dx : 0.0f;
            float m = dx > dy ? dx : dy;
            d = sqrtf(dx_pos * dx_pos + dy_pos2) + (m < 0.0f ? m : 0.0f) - rad;
            if (d >= 0.5f)
              continue;
            aa = d <= -0.5f ? 1.0f : (0.5f - d);
          }
          /* Fast 5-tap frosted backdrop blur from immutable glass snapshot (exact div6: * 43691 >>
           * 18) */
          int px_l = px - 2 >= 0 ? px - 2 : 0;
          int px_r = px + 2 < fb_w ? px + 2 : fb_w - 1;
          uint32_t p0 = src_c[px], p1 = src_c[px_l], p2 = src_c[px_r], p3 = src_u[px],
                   p4 = src_d[px];
          uint32_t dr = ((((p0 >> 16) & 0xFFu) * 2u + ((p1 >> 16) & 0xFFu) + ((p2 >> 16) & 0xFFu) +
                          ((p3 >> 16) & 0xFFu) + ((p4 >> 16) & 0xFFu)) *
                         43691u) >>
                        18;
          uint32_t dg = ((((p0 >> 8) & 0xFFu) * 2u + ((p1 >> 8) & 0xFFu) + ((p2 >> 8) & 0xFFu) +
                          ((p3 >> 8) & 0xFFu) + ((p4 >> 8) & 0xFFu)) *
                         43691u) >>
                        18;
          uint32_t db =
              (((p0 & 0xFFu) * 2u + (p1 & 0xFFu) + (p2 & 0xFFu) + (p3 & 0xFFu) + (p4 & 0xFFu)) *
               43691u) >>
              18;
          float uv_x = (((float)px + 0.5f) - c->x) * inv_w;
          float diag = 1.0f - (uv_x * 0.35f + uv_y * 0.85f);
          if (diag < 0.0f)
            diag = 0.0f;
          float sheen = diag * diag * 0.22f + top_rim;
          uint32_t sr = tr + (uint32_t)((float)shr * sheen);
          if (sr > 255u)
            sr = 255u;
          uint32_t sg = tg + (uint32_t)((float)shg * sheen);
          if (sg > 255u)
            sg = 255u;
          uint32_t sb = tb + (uint32_t)((float)shb * sheen);
          if (sb > 255u)
            sb = 255u;
          uint32_t sa = ta;
          if (!is_interior && bw > 0.0f && d > -bw - 0.5f && ba > 0) {
            float bm = d >= -bw + 0.5f ? 1.0f : (d + bw + 0.5f);
            if (bm < 0.0f)
              bm = 0.0f;
            sr = (uint32_t)((float)sr * (1.0f - bm) + (float)br * bm);
            sg = (uint32_t)((float)sg * (1.0f - bm) + (float)bg * bm);
            sb = (uint32_t)((float)sb * (1.0f - bm) + (float)bb * bm);
            sa = (uint32_t)((float)sa * (1.0f - bm) + (float)ba * bm);
          }
          sa = (uint32_t)((float)sa * aa + 0.5f);
          uint32_t ia = 255u - sa;
          uint32_t or_ = fast_div255(sr * sa + dr * ia);
          uint32_t og_ = fast_div255(sg * sa + dg * ia);
          uint32_t ob_ = fast_div255(sb * sa + db * ia);
          row_ptr[px] = 0xFF000000u | (or_ << 16) | (og_ << 8) | ob_;
        }
      }
      continue;
    }

    /* UI_CMD_RECT */
    int rx0 = (int)floorf(c->x);
    int ry0 = (int)floorf(c->y);
    int rx1 = (int)ceilf(c->x + c->w);
    int ry1 = (int)ceilf(c->y + c->h);
    if (rx1 <= active.x0 || rx0 >= active.x1 || ry1 <= active.y0 || ry0 >= active.y1)
      continue;
    if (rx0 < active.x0)
      rx0 = active.x0;
    if (ry0 < active.y0)
      ry0 = active.y0;
    if (rx1 > active.x1)
      rx1 = active.x1;
    if (ry1 > active.y1)
      ry1 = active.y1;

    int has_grad = (c->color2 != 0 && c->color2 != c->color);
    float inv_h = (c->h > 0.0001f) ? (1.0f / c->h) : 0.0f;
    if (c->radius <= 0.5f && c->border_w <= 0.0f) {
      int span = rx1 - rx0;
      for (int y = ry0; y < ry1; y++) {
        uint32_t col =
            has_grad ? lerp_color(c->color, c->color2, ((float)y - c->y) * inv_h) : c->color;
        blend_span_solid(fb + y * stride_px + rx0, span, col);
      }
      continue;
    }

    float cx = c->x + c->w * 0.5f;
    float cy = c->y + c->h * 0.5f;
    float bx = c->w * 0.5f;
    float by = c->h * 0.5f;
    float rad = c->radius;
    if (rad > bx)
      rad = bx;
    if (rad > by)
      rad = by;

    int in_y0 = (int)ceilf(c->y + rad + c->border_w);
    int in_y1 = (int)floorf(c->y + c->h - rad - c->border_w);
    int in_x0 = (int)ceilf(c->x + c->border_w);
    int in_x1 = (int)floorf(c->x + c->w - c->border_w);
    if (in_x0 < rx0)
      in_x0 = rx0;
    if (in_x1 > rx1)
      in_x1 = rx1;

    int cap_mx0 = (int)ceilf(c->x + rad - 0.5f);
    int cap_mx1 = (int)floorf(c->x + c->w - rad - 0.5f) + 1;
    if (cap_mx0 < rx0)
      cap_mx0 = rx0;
    if (cap_mx1 > rx1)
      cap_mx1 = rx1;
    float by_r = by - rad;

    for (int y = ry0; y < ry1; y++) {
      uint32_t fill =
          has_grad ? lerp_color(c->color, c->color2, ((float)y - c->y) * inv_h) : c->color;
      float fy = (float)y + 0.5f - cy;
      uint32_t *row_ptr = fb + y * stride_px;
      if (y >= in_y0 && y < in_y1 && in_x1 > in_x0) {
        if (rx0 < in_x0)
          rasterize_sdf_span(row_ptr, rx0, in_x0, cx, fy, bx, by, rad, c->border_w, fill,
                             c->border_color);
        blend_span_solid(row_ptr + in_x0, in_x1 - in_x0, fill);
        if (in_x1 < rx1)
          rasterize_sdf_span(row_ptr, in_x1, rx1, cx, fy, bx, by, rad, c->border_w, fill,
                             c->border_color);
      } else if (cap_mx1 > cap_mx0 && fabsf(fy) >= by_r) {
        if (rx0 < cap_mx0)
          rasterize_sdf_span(row_ptr, rx0, cap_mx0, cx, fy, bx, by, rad, c->border_w, fill,
                             c->border_color);
        float d_flat = fabsf(fy) - by;
        if (d_flat <= 0.5f) {
          float cov = d_flat < -0.5f ? 1.0f : (0.5f - d_flat);
          int is_b = (c->border_w > 0.0f) && d_flat > -c->border_w;
          uint32_t flat_col = is_b ? c->border_color : fill;
          uint32_t flat_a = (uint32_t)((float)(flat_col >> 24) * cov);
          if (flat_a == 255u) {
            blend_span_solid(row_ptr + cap_mx0, cap_mx1 - cap_mx0, flat_col);
          } else if (flat_a != 0u) {
            rasterize_sdf_span(row_ptr, cap_mx0, cap_mx1, cx, fy, bx, by, rad, c->border_w, fill,
                               c->border_color);
          }
        }
        if (cap_mx1 < rx1)
          rasterize_sdf_span(row_ptr, cap_mx1, rx1, cx, fy, bx, by, rad, c->border_w, fill,
                             c->border_color);
      } else {
        rasterize_sdf_span(row_ptr, rx0, rx1, cx, fy, bx, by, rad, c->border_w, fill,
                           c->border_color);
      }
    }
  }
}

typedef struct {
  CpuRenderer *r;
  int tid;
} WorkerArg;

/* Persistent worker thread pool */
struct CpuRenderer {
  int width, height, stride_px;
  int tiles_x, tiles_y, total_tiles;
  uint32_t *fb;
  size_t fb_cap_bytes;
  int tiles_cap;
  uint32_t *prev_hashes;
  uint32_t *curr_hashes;
  uint8_t *scroll_skip;
  int *dirty_list;
  int dirty_count;

  PreparedCmd *prep_cmds;
  int prep_cap;
  int prep_count;
  uint8_t *tile_dirty;
  int *tile_occl;
  int *tile_counts;
  int *tile_offsets;
  int *tile_cursor;
  int *tile_bins;
  int tile_bins_cap;
  _Alignas(64) int next_dirty_idx;

  uint32_t *glass_snap;
  size_t glass_snap_cap;
  int glass_snap_y0;
  int glass_snap_y1;
  int job_phase_mode;
  int job_glass_split;

  const ShapedRun **frame_runs;
  int frame_runs_cap;
  uint32_t last_atlas_reset_gen;

  const DrawCmd *job_cmds;
  int job_cmd_count;
  const uint8_t *job_text;
  int job_text_len;
  const uint8_t *job_atlas;
  int job_atlas_w;

  int num_threads;
  WorkerArg worker_args[MAX_WORKERS];
#ifdef _WIN32
  HANDLE workers[MAX_WORKERS];
  CRITICAL_SECTION mu;
  CONDITION_VARIABLE cv_start;
  CONDITION_VARIABLE cv_done;
#else
  pthread_t workers[MAX_WORKERS];
  pthread_mutex_t mu;
  pthread_cond_t cv_start;
  pthread_cond_t cv_done;
#endif
  int job_gen;
  int active_workers;
  int shutdown;
};

static void run_worker_slice(CpuRenderer *r, int tid) {
  (void)tid;
  int n = r->dirty_count;
  int phase = r->job_phase_mode;
  int split = r->job_glass_split;
  for (;;) {
#ifdef _WIN32
    int start = (int)InterlockedExchangeAdd((volatile LONG *)&r->next_dirty_idx, 4);
#else
    int start = __atomic_fetch_add(&r->next_dirty_idx, 4, __ATOMIC_RELAXED);
#endif
    if (start >= n)
      break;
    int end = start + 4;
    if (end > n)
      end = n;
    for (int i = start; i < end; i++) {
      int idx = r->dirty_list[i];
      int off = r->tile_offsets[idx];
      int cnt = r->tile_counts[idx];
      if (cnt <= 0)
        continue;
      if (phase == 1 && r->tile_bins[off] >= split)
        continue;
      if (phase == 2 && r->tile_bins[off + cnt - 1] < split)
        continue;
      int tx = idx % r->tiles_x;
      int ty = idx / r->tiles_x;
      rasterize_tile(r->fb, r->stride_px, r->width, r->height, tx * TILE_W, ty * TILE_H,
                     (tx + 1) * TILE_W, (ty + 1) * TILE_H, r->job_cmds, r->prep_cmds,
                     r->tile_bins + off, cnt, r->job_text, r->job_text_len, r->frame_runs,
                     r->job_atlas, r->job_atlas_w, r->glass_snap, r->glass_snap_y0,
                     r->glass_snap_y1, phase, split);
    }
  }
}

static void dispatch_dirty_tiles(CpuRenderer *r) {
  r->next_dirty_idx = 0;
  if (r->num_threads > 1 && r->dirty_count >= 28) {
#ifdef _WIN32
    EnterCriticalSection(&r->mu);
    r->active_workers = r->num_threads - 1;
    r->job_gen++;
    WakeAllConditionVariable(&r->cv_start);
    LeaveCriticalSection(&r->mu);

    run_worker_slice(r, 0);

    EnterCriticalSection(&r->mu);
    while (r->active_workers > 0) {
      SleepConditionVariableCS(&r->cv_done, &r->mu, INFINITE);
    }
    LeaveCriticalSection(&r->mu);
#else
    pthread_mutex_lock(&r->mu);
    r->active_workers = r->num_threads - 1;
    r->job_gen++;
    pthread_cond_broadcast(&r->cv_start);
    pthread_mutex_unlock(&r->mu);

    run_worker_slice(r, 0);

    pthread_mutex_lock(&r->mu);
    while (r->active_workers > 0) {
      pthread_cond_wait(&r->cv_done, &r->mu);
    }
    pthread_mutex_unlock(&r->mu);
#endif
  } else {
    run_worker_slice(r, 0);
  }
}

#ifdef _WIN32
static DWORD WINAPI worker_loop(LPVOID arg) {
  WorkerArg *wa = (WorkerArg *)arg;
  CpuRenderer *r = wa->r;
  int tid = wa->tid;
  int seen_gen = 0;

  for (;;) {
    EnterCriticalSection(&r->mu);
    while (!r->shutdown && r->job_gen == seen_gen) {
      SleepConditionVariableCS(&r->cv_start, &r->mu, INFINITE);
    }
    if (r->shutdown) {
      LeaveCriticalSection(&r->mu);
      break;
    }
    seen_gen = r->job_gen;
    LeaveCriticalSection(&r->mu);

    run_worker_slice(r, tid);

    EnterCriticalSection(&r->mu);
    r->active_workers--;
    if (r->active_workers == 0) {
      WakeConditionVariable(&r->cv_done);
    }
    LeaveCriticalSection(&r->mu);
  }
  return 0;
}
#else
static void *worker_loop(void *arg) {
  WorkerArg *wa = (WorkerArg *)arg;
  CpuRenderer *r = wa->r;
  int tid = wa->tid;
  int seen_gen = 0;

  for (;;) {
    pthread_mutex_lock(&r->mu);
    while (!r->shutdown && r->job_gen == seen_gen) {
      pthread_cond_wait(&r->cv_start, &r->mu);
    }
    if (r->shutdown) {
      pthread_mutex_unlock(&r->mu);
      break;
    }
    seen_gen = r->job_gen;
    pthread_mutex_unlock(&r->mu);

    run_worker_slice(r, tid);

    pthread_mutex_lock(&r->mu);
    r->active_workers--;
    if (r->active_workers == 0) {
      pthread_cond_signal(&r->cv_done);
    }
    pthread_mutex_unlock(&r->mu);
  }
  return NULL;
}
#endif

static int alloc_buffers(CpuRenderer *r, int width, int height) {
  if (width < 1)
    width = 1;
  if (height < 1)
    height = 1;
  r->width = width;
  r->height = height;
  r->stride_px = ((width + STRIDE_ALIGN_PX - 1) / STRIDE_ALIGN_PX) * STRIDE_ALIGN_PX;
  r->tiles_x = (width + TILE_W - 1) / TILE_W;
  r->tiles_y = (height + TILE_H - 1) / TILE_H;
  r->total_tiles = r->tiles_x * r->tiles_y;

  size_t fb_bytes = (size_t)r->stride_px * (size_t)r->height * sizeof(uint32_t);
  if (!r->fb || fb_bytes > r->fb_cap_bytes) {
#ifdef _WIN32
    if (r->fb)
      _aligned_free(r->fb);
#else
    free(r->fb);
#endif
    size_t new_cap = fb_bytes + (fb_bytes >> 1); /* 1.5x high-water-mark headroom */
    if (new_cap < 4u * 1024u * 1024u)
      new_cap = 4u * 1024u * 1024u;
#ifdef _WIN32
    r->fb = (uint32_t *)_aligned_malloc(new_cap, 64);
#else
    if (posix_memalign((void **)&r->fb, 64, new_cap) != 0)
      r->fb = NULL;
#endif
    r->fb_cap_bytes = r->fb ? new_cap : 0;
  }
  if (!r->fb)
    return -1;
  memset(r->fb, 0, fb_bytes);

  if (r->total_tiles > r->tiles_cap) {
    free(r->prev_hashes);
    free(r->curr_hashes);
    free(r->scroll_skip);
    free(r->dirty_list);
    free(r->tile_dirty);
    free(r->tile_occl);
    free(r->tile_counts);
    free(r->tile_offsets);
    free(r->tile_cursor);
    int new_tcap = r->total_tiles + (r->total_tiles >> 1) + 64;
    r->prev_hashes = (uint32_t *)malloc((size_t)new_tcap * sizeof(uint32_t));
    r->curr_hashes = (uint32_t *)malloc((size_t)new_tcap * sizeof(uint32_t));
    r->scroll_skip = (uint8_t *)calloc((size_t)new_tcap, 1);
    r->dirty_list = (int *)malloc((size_t)new_tcap * sizeof(int));
    r->tile_dirty = (uint8_t *)calloc((size_t)new_tcap, 1);
    r->tile_occl = (int *)calloc((size_t)new_tcap, sizeof(int));
    r->tile_counts = (int *)calloc((size_t)new_tcap, sizeof(int));
    r->tile_offsets = (int *)calloc((size_t)new_tcap + 1, sizeof(int));
    r->tile_cursor = (int *)calloc((size_t)new_tcap, sizeof(int));
    if (!r->prev_hashes || !r->curr_hashes || !r->scroll_skip || !r->dirty_list || !r->tile_dirty ||
        !r->tile_occl || !r->tile_counts || !r->tile_offsets || !r->tile_cursor) {
      r->tiles_cap = 0;
      return -1;
    }
    r->tiles_cap = new_tcap;
  } else if (r->scroll_skip) {
    memset(r->scroll_skip, 0, (size_t)r->total_tiles);
  }
  if (r->prev_hashes)
    memset(r->prev_hashes, 0xA5, (size_t)r->total_tiles * sizeof(uint32_t));
  return 0;
}

CpuRenderer *cpu_renderer_create(int width, int height, int num_threads) {
  ui_font_init();
  CpuRenderer *r = (CpuRenderer *)calloc(1, sizeof(CpuRenderer));
  if (!r)
    return NULL;
  if (num_threads < 1)
    num_threads = 1;
  if (num_threads > MAX_WORKERS)
    num_threads = MAX_WORKERS;
  r->num_threads = num_threads;
  if (alloc_buffers(r, width, height) != 0) {
#ifdef _WIN32
    if (r->fb)
      _aligned_free(r->fb);
#else
    free(r->fb);
#endif
    free(r->prev_hashes);
    free(r->curr_hashes);
    free(r->scroll_skip);
    free(r->dirty_list);
    free(r->tile_dirty);
    free(r->tile_occl);
    free(r->tile_counts);
    free(r->tile_offsets);
    free(r->tile_cursor);
    free(r);
    return NULL;
  }

#ifdef _WIN32
  InitializeCriticalSection(&r->mu);
  InitializeConditionVariable(&r->cv_start);
  InitializeConditionVariable(&r->cv_done);
  for (int t = 1; t < r->num_threads; t++) {
    r->worker_args[t].r = r;
    r->worker_args[t].tid = t;
    r->workers[t] = CreateThread(NULL, 0, worker_loop, &r->worker_args[t], 0, NULL);
    if (!r->workers[t]) {
      r->num_threads = t;
      break;
    }
  }
#else
  pthread_mutex_init(&r->mu, NULL);
  pthread_cond_init(&r->cv_start, NULL);
  pthread_cond_init(&r->cv_done, NULL);
  for (int t = 1; t < r->num_threads; t++) {
    r->worker_args[t].r = r;
    r->worker_args[t].tid = t;
    if (pthread_create(&r->workers[t], NULL, worker_loop, &r->worker_args[t]) != 0) {
      r->num_threads = t;
      break;
    }
  }
#endif
  return r;
}

void cpu_renderer_destroy(CpuRenderer *r) {
  if (!r)
    return;
#ifdef _WIN32
  EnterCriticalSection(&r->mu);
  r->shutdown = 1;
  WakeAllConditionVariable(&r->cv_start);
  LeaveCriticalSection(&r->mu);
  for (int t = 1; t < r->num_threads; t++) {
    if (r->workers[t]) {
      WaitForSingleObject(r->workers[t], INFINITE);
      CloseHandle(r->workers[t]);
    }
  }
  DeleteCriticalSection(&r->mu);
#else
  pthread_mutex_lock(&r->mu);
  r->shutdown = 1;
  pthread_cond_broadcast(&r->cv_start);
  pthread_mutex_unlock(&r->mu);
  for (int t = 1; t < r->num_threads; t++) {
    pthread_join(r->workers[t], NULL);
  }
  pthread_mutex_destroy(&r->mu);
  pthread_cond_destroy(&r->cv_start);
  pthread_cond_destroy(&r->cv_done);
#endif
#ifdef _WIN32
  if (r->fb)
    _aligned_free(r->fb);
#else
  free(r->fb);
#endif
  free(r->prev_hashes);
  free(r->curr_hashes);
  free(r->scroll_skip);
  free(r->dirty_list);
  free(r->prep_cmds);
  free(r->tile_dirty);
  free(r->tile_occl);
  free(r->tile_counts);
  free(r->tile_offsets);
  free(r->tile_cursor);
  free(r->tile_bins);
  free(r->glass_snap);
  free(r->frame_runs);
  free(r);
}

void cpu_renderer_resize(CpuRenderer *r, int width, int height) {
  if (!r || (r->width == width && r->height == height))
    return;
  alloc_buffers(r, width, height);
}

void cpu_renderer_invalidate(CpuRenderer *r) {
  if (r && r->prev_hashes) {
    memset(r->prev_hashes, 0xA5, (size_t)r->total_tiles * sizeof(uint32_t));
  }
}

uint32_t *cpu_renderer_pixels(CpuRenderer *r, int *out_stride_px) {
  if (out_stride_px)
    *out_stride_px = r->stride_px;
  return r->fb;
}

/* Scroll-blit disabled to prevent stale interior tile hover smears; always redraw dirty clipped
 * tiles. */
static int apply_scroll_blits(CpuRenderer *r, const DrawCmd *cmds, int cmd_count, int *min_tx,
                              int *min_ty, int *max_tx, int *max_ty) {
  (void)cmds;
  (void)cmd_count;
  (void)min_tx;
  (void)min_ty;
  (void)max_tx;
  (void)max_ty;
  memset(r->scroll_skip, 0, (size_t)r->total_tiles);
  return 0;
}

void cpu_renderer_render(CpuRenderer *r, const DrawCmd *cmds, int cmd_count,
                         const uint8_t *text_buf, int text_len, UIFrameStats *out_stats) {
  if (!r || !r->fb || !r->prev_hashes || !r->curr_hashes || !r->dirty_list || !r->tile_dirty ||
      !r->tile_occl || !r->tile_counts || !r->tile_offsets || !r->tile_cursor) {
    return;
  }
  if (cmd_count < 0)
    cmd_count = 0;
  double t0 = now_ms();
  int total = r->total_tiles;
  for (int i = 0; i < total; i++)
    r->curr_hashes[i] = 2166136261u;

  /* Pre-shape & rasterize all text on main thread so workers only read immutable atlas */
  if (cmd_count > r->frame_runs_cap) {
    int new_cap = cmd_count + 128;
    const ShapedRun **nr =
        (const ShapedRun **)realloc(r->frame_runs, (size_t)new_cap * sizeof(ShapedRun *));
    if (!nr)
      return;
    r->frame_runs = nr;
    r->frame_runs_cap = new_cap;
  }
  if (cmd_count > r->prep_cap) {
    int new_cap = cmd_count + 128;
    PreparedCmd *np = (PreparedCmd *)realloc(r->prep_cmds, (size_t)new_cap * sizeof(PreparedCmd));
    if (!np)
      return;
    r->prep_cmds = np;
    r->prep_cap = new_cap;
  }
  int use_ft = font_engine_is_active();
  uint32_t gen_before = use_ft ? font_atlas_reset_gen() : 0;
  for (int pass = 0; pass < 2; pass++) {
    if (use_ft)
      font_shape_batch_begin();
    for (int i = 0; i < cmd_count; i++) {
      r->frame_runs[i] = NULL;
      if (use_ft && (cmds[i].kind == UI_CMD_TEXT || cmds[i].kind == UI_CMD_TEXT_SDF)) {
        if ((cmds[i].color >> 24) == 0 || !cmd_coords_finite(&cmds[i]))
          continue;
        int off = (int)cmds[i].color2;
        int len = (int)cmds[i].border_color;
        if (off >= 0 && len > 0 && off <= text_len && len <= text_len - off) {
          int px = (int)roundf(cmds[i].w);
          int fid = (int)roundf(cmds[i].h);
          r->frame_runs[i] = font_shape_text_locked(text_buf + off, len, fid, px);
        }
      }
    }
    if (use_ft)
      font_shape_batch_end();
    if (!use_ft)
      break;
    uint32_t gen_after = font_atlas_reset_gen();
    if (gen_after != r->last_atlas_reset_gen) {
      cpu_renderer_invalidate(r);
      r->last_atlas_reset_gen = gen_after;
    }
    if (gen_after == gen_before)
      break;
    gen_before = gen_after;
  }

  int min_tx = r->tiles_x, min_ty = r->tiles_y, max_tx = -1, max_ty = -1;
  int scroll_saved = apply_scroll_blits(r, cmds, cmd_count, &min_tx, &min_ty, &max_tx, &max_ty);
  int has_scroll_skip = (scroll_saved > 0);

  /* Per-tile hashing + PreparedCmd collection (respecting clip stack) */
  ClipRect cstack[MAX_CLIP_DEPTH];
  int ctop = 0;
  int clip_overflow = 0;
  cstack[0] = (ClipRect){0, 0, r->width, r->height};
  int prep_count = 0;
  int first_glass_prep = -1;
  int has_any_occl = 0;
  int gy0 = r->height, gy1 = 0;

  for (int i = 0; i < cmd_count; i++) {
    const DrawCmd *c = &cmds[i];
    if (c->kind == UI_CMD_CLIP_PUSH) {
      if (ctop + 1 < MAX_CLIP_DEPTH && isfinite(c->x) && isfinite(c->y) && isfinite(c->w) &&
          isfinite(c->h)) {
        ClipRect nc = {(int)floorf(c->x), (int)floorf(c->y), (int)ceilf(c->x + c->w),
                       (int)ceilf(c->y + c->h)};
        cstack[ctop + 1] = clip_intersect(cstack[ctop], nc);
        ctop++;
      } else {
        clip_overflow++;
      }
      continue;
    }
    if (c->kind == UI_CMD_CLIP_POP) {
      if (clip_overflow > 0)
        clip_overflow--;
      else if (ctop > 0)
        ctop--;
      continue;
    }
    if (c->kind == UI_CMD_SCROLL_BLIT)
      continue;
    if (!cmd_coords_finite(c))
      continue;

    ClipRect clip = cstack[ctop];
    if (clip.x0 >= clip.x1 || clip.y0 >= clip.y1)
      continue;

    if (c->kind == UI_CMD_TEXT || c->kind == UI_CMD_TEXT_SDF || c->kind == UI_CMD_LINE ||
        c->kind == UI_CMD_SHADOW) {
      if ((c->color >> 24) == 0)
        continue;
    } else if (c->kind == UI_CMD_RECT) {
      if ((c->color >> 24) == 0 && (c->color2 >> 24) == 0 &&
          (c->border_w <= 0.0f || (c->border_color >> 24) == 0)) {
        continue;
      }
    } else if (c->kind == UI_CMD_IMAGE) {
      if (c->color != 0 && (c->color >> 24) == 0)
        continue;
    }

    float x0 = c->x, y0 = c->y, x1, y1;
    int occl_x0 = 0, occl_y0 = 0, occl_x1 = 0, occl_y1 = 0;
    uint32_t chash = 2166136261u;
    chash = fnv1a_u32(chash, (uint32_t)c->kind);
    chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->x * 16.0f));
    chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->y * 16.0f));
    chash = fnv1a_u32(chash, c->color);
    chash = fnv1a_u32(chash, (uint32_t)clip.x0 ^ ((uint32_t)clip.y0 << 16));
    chash = fnv1a_u32(chash, (uint32_t)clip.x1 ^ ((uint32_t)clip.y1 << 16));

    if (c->kind == UI_CMD_SHADOW) {
      if (c->w <= 0.0f || c->h <= 0.0f)
        continue;
      float blur = c->border_w > 1.0f ? c->border_w : 1.0f;
      float pad = ceilf(blur * 1.65f);
      x0 = c->x - pad;
      y0 = c->y - pad;
      x1 = c->x + c->w + pad;
      y1 = c->y + c->h + pad;
      chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->w * 16.0f));
      chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->h * 16.0f));
      chash = fnv1a_u32(chash, (uint32_t)(int)(blur * 10.0f));
      chash = fnv1a_u32(chash, (uint32_t)(int)(c->radius * 10.0f));
    } else if (c->kind == UI_CMD_LINE) {
      float half_w = (c->border_w > 0.25f ? c->border_w : 1.0f) * 0.5f + 2.0f;
      x0 = (c->x < c->w ? c->x : c->w) - half_w;
      y0 = (c->y < c->h ? c->y : c->h) - half_w;
      x1 = (c->x > c->w ? c->x : c->w) + half_w;
      y1 = (c->y > c->h ? c->y : c->h) + half_w;
      chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->w * 16.0f));
      chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->h * 16.0f));
      chash = fnv1a_u32(chash, (uint32_t)(int)(c->border_w * 10.0f));
    } else if (c->kind == UI_CMD_TEXT || c->kind == UI_CMD_TEXT_SDF) {
      int off = (int)c->color2;
      int len = (int)c->border_color;
      const ShapedRun *run = r->frame_runs[i];
      if (run) {
        x1 = x0 + run->width + 16.0f;
        y1 = y0 + run->height + 8.0f;
        x0 -= 2.0f;
        y0 -= 2.0f;
      } else {
        int scale = (int)roundf(c->w) / 8;
        if (scale < 1)
          scale = 1;
        x1 = x0 + (float)(len * 8 * scale);
        y1 = y0 + (float)(8 * scale);
      }
      chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->w));
      chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->h));
      if (run && len <= 256) {
        chash = fnv1a_u32(chash, (uint32_t)run->hash);
        chash = fnv1a_u32(chash, (uint32_t)(run->hash >> 32));
      } else if (off >= 0 && len > 0 && off <= text_len && len <= text_len - off) {
        for (int k = 0; k < len; k++) {
          chash = (chash ^ text_buf[off + k]) * 0x9E3779B1u;
        }
      }
    } else if (c->kind == UI_CMD_IMAGE) {
      const UITexture *tex = ui_texture_get(c->color2);
      x1 = x0 + c->w;
      y1 = y0 + c->h;
      chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->w * 16.0f));
      chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->h * 16.0f));
      chash = fnv1a_u32(chash, c->color2);
      chash = fnv1a_u32(chash, tex ? tex->version : 0u);
      chash = fnv1a_u32(chash, tex ? (uint32_t)tex->w : 0u);
      chash = fnv1a_u32(chash, tex ? (uint32_t)tex->h : 0u);
      chash = fnv1a_u32(chash, (uint32_t)(int)(c->radius * 10.0f));
    } else {
      x1 = x0 + c->w;
      y1 = y0 + c->h;
      chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->w * 16.0f));
      chash = fnv1a_u32(chash, (uint32_t)(int)roundf(c->h * 16.0f));
      chash = fnv1a_u32(chash, c->color2);
      chash = fnv1a_u32(chash, c->border_color);
      chash = fnv1a_u32(chash, (uint32_t)(int)(c->radius * 10.0f));
      chash = fnv1a_u32(chash, (uint32_t)(int)(c->border_w * 10.0f));
      if (c->kind == UI_CMD_RECT && (c->color >> 24) == 255u &&
          (c->color2 == 0 || c->color2 == c->color)) {
        if (c->radius <= 0.5f && c->border_w <= 0.0f) {
          occl_x0 = (int)ceilf(c->x);
          occl_y0 = (int)ceilf(c->y);
          occl_x1 = (int)floorf(c->x + c->w);
          occl_y1 = (int)floorf(c->y + c->h);
        } else {
          float pad_x = c->radius + c->border_w + 0.5f;
          float pad_y = c->border_w + 0.5f;
          occl_x0 = (int)ceilf(c->x + pad_x);
          occl_y0 = (int)ceilf(c->y + pad_y);
          occl_x1 = (int)floorf(c->x + c->w - pad_x);
          occl_y1 = (int)floorf(c->y + c->h - pad_y);
        }
        if (occl_x0 < clip.x0)
          occl_x0 = clip.x0;
        if (occl_y0 < clip.y0)
          occl_y0 = clip.y0;
        if (occl_x1 > clip.x1)
          occl_x1 = clip.x1;
        if (occl_y1 > clip.y1)
          occl_y1 = clip.y1;
        if (occl_x1 - occl_x0 >= TILE_W && occl_y1 - occl_y0 >= TILE_H) {
          has_any_occl = 1;
        } else {
          occl_x0 = occl_y0 = occl_x1 = occl_y1 = 0;
        }
      }
    }

    int ix0 = (int)floorf(x0);
    if (ix0 < clip.x0)
      ix0 = clip.x0;
    int iy0 = (int)floorf(y0);
    if (iy0 < clip.y0)
      iy0 = clip.y0;
    int ix1 = (int)ceilf(x1);
    if (ix1 > clip.x1)
      ix1 = clip.x1;
    int iy1 = (int)ceilf(y1);
    if (iy1 > clip.y1)
      iy1 = clip.y1;
    if (ix0 >= ix1 || iy0 >= iy1)
      continue;

    int tx0 = ix0 / TILE_W;
    int ty0 = iy0 / TILE_H;
    int tx1 = (ix1 - 1) / TILE_W;
    int ty1 = (iy1 - 1) / TILE_H;
    if (tx0 < 0)
      tx0 = 0;
    if (ty0 < 0)
      ty0 = 0;
    if (tx1 >= r->tiles_x)
      tx1 = r->tiles_x - 1;
    if (ty1 >= r->tiles_y)
      ty1 = r->tiles_y - 1;

    if (c->kind == UI_CMD_GLASS) {
      if (first_glass_prep < 0)
        first_glass_prep = prep_count;
      if (iy0 < gy0)
        gy0 = iy0;
      if (iy1 > gy1)
        gy1 = iy1;
    }
    r->prep_cmds[prep_count].cmd_idx = i;
    r->prep_cmds[prep_count].clip = clip;
    r->prep_cmds[prep_count].tx0 = tx0;
    r->prep_cmds[prep_count].ty0 = ty0;
    r->prep_cmds[prep_count].tx1 = tx1;
    r->prep_cmds[prep_count].ty1 = ty1;
    r->prep_cmds[prep_count].occl_x0 = occl_x0;
    r->prep_cmds[prep_count].occl_y0 = occl_y0;
    r->prep_cmds[prep_count].occl_x1 = occl_x1;
    r->prep_cmds[prep_count].occl_y1 = occl_y1;
    prep_count++;

    for (int ty = ty0; ty <= ty1; ty++) {
      uint32_t *row = r->curr_hashes + ty * r->tiles_x;
      for (int tx = tx0; tx <= tx1; tx++) {
        row[tx] = fnv1a_u32(row[tx], chash);
      }
    }
  }

  int dcount = 0;
  for (int i = 0; i < total; i++) {
    if (r->curr_hashes[i] != r->prev_hashes[i]) {
      r->prev_hashes[i] = r->curr_hashes[i];
      if (has_scroll_skip && r->scroll_skip[i]) {
        /* Surviving scrolled tile: pixels already shifted by memmove. */
        r->tile_dirty[i] = 0;
        continue;
      }
      r->tile_dirty[i] = 1;
      r->dirty_list[dcount++] = i;
      int tx = i % r->tiles_x;
      int ty = i / r->tiles_x;
      if (tx < min_tx)
        min_tx = tx;
      if (ty < min_ty)
        min_ty = ty;
      if (tx > max_tx)
        max_tx = tx;
      if (ty > max_ty)
        max_ty = ty;
    } else {
      r->tile_dirty[i] = 0;
    }
  }

  int glass_dirty = 0;
  int dirty_gy0 = r->height, dirty_gy1 = 0;
  r->prep_count = prep_count;
  if (dcount > 0) {
    /* Per-tile command binning using preallocated arrays. */
    for (int d = 0; d < dcount; d++) {
      int tidx = r->dirty_list[d];
      r->tile_counts[tidx] = 0;
      r->tile_occl[tidx] = 0;
    }
    int tx_stride = r->tiles_x;
    if (has_any_occl) {
      int occl_limit = first_glass_prep >= 0 ? first_glass_prep : prep_count;
      for (int p = 0; p < occl_limit; p++) {
        const PreparedCmd *pc = &r->prep_cmds[p];
        if (pc->occl_x1 <= pc->occl_x0)
          continue;
        int otx0 = (pc->occl_x0 + TILE_W - 1) / TILE_W;
        int oty0 = (pc->occl_y0 + TILE_H - 1) / TILE_H;
        int otx1 = (pc->occl_x1 / TILE_W) - 1;
        int oty1 = (pc->occl_y1 / TILE_H) - 1;
        if (pc->occl_x1 >= r->width)
          otx1 = r->tiles_x - 1;
        if (pc->occl_y1 >= r->height)
          oty1 = r->tiles_y - 1;
        if (otx0 < min_tx)
          otx0 = min_tx;
        if (oty0 < min_ty)
          oty0 = min_ty;
        if (otx1 > max_tx)
          otx1 = max_tx;
        if (oty1 > max_ty)
          oty1 = max_ty;
        for (int ty = oty0; ty <= oty1; ty++) {
          int row_base = ty * tx_stride;
          for (int tx = otx0; tx <= otx1; tx++) {
            int tidx = row_base + tx;
            if (r->tile_dirty[tidx])
              r->tile_occl[tidx] = p;
          }
        }
      }
    }
    for (int p = 0; p < prep_count; p++) {
      const PreparedCmd *pc = &r->prep_cmds[p];
      if (pc->tx1 < min_tx || pc->tx0 > max_tx || pc->ty1 < min_ty || pc->ty0 > max_ty)
        continue;
      int cty0 = pc->ty0 < min_ty ? min_ty : pc->ty0;
      int cty1 = pc->ty1 > max_ty ? max_ty : pc->ty1;
      int ctx0 = pc->tx0 < min_tx ? min_tx : pc->tx0;
      int ctx1 = pc->tx1 > max_tx ? max_tx : pc->tx1;
      int is_glass = (first_glass_prep >= 0 && cmds[pc->cmd_idx].kind == UI_CMD_GLASS);
      for (int ty = cty0; ty <= cty1; ty++) {
        int row_base = ty * tx_stride;
        for (int tx = ctx0; tx <= ctx1; tx++) {
          int tidx = row_base + tx;
          if (r->tile_dirty[tidx] && p >= r->tile_occl[tidx]) {
            r->tile_counts[tidx]++;
            if (is_glass) {
              glass_dirty = 1;
              int tpy0 = ty * TILE_H;
              int tpy1 = (ty + 1) * TILE_H;
              if (tpy0 < dirty_gy0)
                dirty_gy0 = tpy0;
              if (tpy1 > dirty_gy1)
                dirty_gy1 = tpy1;
            }
          }
        }
      }
    }
    int total_refs = 0;
    for (int d = 0; d < dcount; d++) {
      int tidx = r->dirty_list[d];
      r->tile_offsets[tidx] = total_refs;
      r->tile_cursor[tidx] = total_refs;
      total_refs += r->tile_counts[tidx];
    }
    if (total_refs > r->tile_bins_cap) {
      int new_cap = total_refs + (total_refs >> 1);
      if (new_cap < 4096)
        new_cap = 4096;
      int *nb = (int *)realloc(r->tile_bins, (size_t)new_cap * sizeof(int));
      if (nb) {
        r->tile_bins = nb;
        r->tile_bins_cap = new_cap;
      }
    }
    if (r->tile_bins && total_refs <= r->tile_bins_cap && total_refs > 0) {
      for (int p = 0; p < prep_count; p++) {
        const PreparedCmd *pc = &r->prep_cmds[p];
        if (pc->tx1 < min_tx || pc->tx0 > max_tx || pc->ty1 < min_ty || pc->ty0 > max_ty)
          continue;
        int cty0 = pc->ty0 < min_ty ? min_ty : pc->ty0;
        int cty1 = pc->ty1 > max_ty ? max_ty : pc->ty1;
        int ctx0 = pc->tx0 < min_tx ? min_tx : pc->tx0;
        int ctx1 = pc->tx1 > max_tx ? max_tx : pc->tx1;
        for (int ty = cty0; ty <= cty1; ty++) {
          int row_base = ty * tx_stride;
          for (int tx = ctx0; tx <= ctx1; tx++) {
            int tidx = row_base + tx;
            if (r->tile_dirty[tidx] && p >= r->tile_occl[tidx]) {
              r->tile_bins[r->tile_cursor[tidx]++] = p;
            }
          }
        }
      }
    }
  }

  int aw = 0, ah = 0;
  r->dirty_count = dcount;
  r->next_dirty_idx = 0;
  r->job_cmds = cmds;
  r->job_cmd_count = cmd_count;
  r->job_text = text_buf;
  r->job_text_len = text_len;
  r->job_atlas = use_ft ? font_atlas_pixels(&aw, &ah) : NULL;
  r->job_atlas_w = aw;

  if (dcount > 0 && r->tile_bins) {
    if (first_glass_prep < 0 || !glass_dirty) {
      r->job_phase_mode = 0;
      r->job_glass_split = 0;
      dispatch_dirty_tiles(r);
    } else {
      /* Rasterize backdrop commands strictly before the first glass panel. */
      r->job_phase_mode = 1;
      r->job_glass_split = first_glass_prep;
      dispatch_dirty_tiles(r);

      /* Snapshot the immutable backdrop band covering dirty glass tiles (+-2 px halo). */
      int band_y0 = gy0 > dirty_gy0 ? gy0 : dirty_gy0;
      int band_y1 = gy1 < dirty_gy1 ? gy1 : dirty_gy1;
      int snap_y0 = band_y0 > 2 ? band_y0 - 2 : 0;
      int snap_y1 = band_y1 + 2 < r->height ? band_y1 + 2 : r->height;
      if (snap_y1 > snap_y0) {
        size_t snap_bytes = (size_t)(snap_y1 - snap_y0) * (size_t)r->stride_px * sizeof(uint32_t);
        if (snap_bytes > r->glass_snap_cap) {
          size_t new_cap = snap_bytes + (snap_bytes >> 1);
          if (new_cap < 256u * 1024u)
            new_cap = 256u * 1024u;
          uint32_t *ns = (uint32_t *)realloc(r->glass_snap, new_cap);
          if (ns) {
            r->glass_snap = ns;
            r->glass_snap_cap = new_cap;
          }
        }
        if (r->glass_snap && snap_bytes <= r->glass_snap_cap) {
          memcpy(r->glass_snap, r->fb + (size_t)snap_y0 * (size_t)r->stride_px, snap_bytes);
          r->glass_snap_y0 = snap_y0;
          r->glass_snap_y1 = snap_y1;
        } else {
          r->glass_snap_y0 = r->glass_snap_y1 = 0;
        }
      } else {
        r->glass_snap_y0 = r->glass_snap_y1 = 0;
      }

      /* Rasterize glass panels and foreground commands in parallel using the snapshot. */
      r->job_phase_mode = 2;
      r->job_glass_split = first_glass_prep;
      dispatch_dirty_tiles(r);
    }
  }

  double t1 = now_ms();
  if (out_stats) {
    out_stats->dirty_tiles = dcount;
    out_stats->total_tiles = total;
    out_stats->scroll_saved_tiles = scroll_saved;
    out_stats->render_ms = t1 - t0;
    if (max_tx >= min_tx && max_ty >= min_ty) {
      int dx0 = min_tx * TILE_W;
      int dy0 = min_ty * TILE_H;
      int dx1 = (max_tx + 1) * TILE_W;
      int dy1 = (max_ty + 1) * TILE_H;
      if (dx1 > r->width)
        dx1 = r->width;
      if (dy1 > r->height)
        dy1 = r->height;
      out_stats->dirty_x = dx0;
      out_stats->dirty_y = dy0;
      out_stats->dirty_w = dx1 - dx0;
      out_stats->dirty_h = dy1 - dy0;
    } else {
      out_stats->dirty_x = out_stats->dirty_y = 0;
      out_stats->dirty_w = out_stats->dirty_h = 0;
    }
  }
}

int cpu_renderer_save_ppm(const CpuRenderer *r, const char *path) {
  if (!r || !r->fb)
    return -1;
  FILE *f = fopen(path, "wb");
  if (!f)
    return -1;
  fprintf(f, "P6\n%d %d\n255\n", r->width, r->height);
  uint8_t *row = (uint8_t *)malloc((size_t)r->width * 3);
  if (!row) {
    fclose(f);
    return -1;
  }
  for (int y = 0; y < r->height; y++) {
    const uint32_t *src = r->fb + y * r->stride_px;
    for (int x = 0; x < r->width; x++) {
      uint32_t p = src[x];
      row[x * 3 + 0] = (uint8_t)((p >> 16) & 0xFF);
      row[x * 3 + 1] = (uint8_t)((p >> 8) & 0xFF);
      row[x * 3 + 2] = (uint8_t)(p & 0xFF);
    }
    fwrite(row, 1, (size_t)r->width * 3, f);
  }
  free(row);
  fclose(f);
  return 0;
}
