#ifndef TIVEN_UI_HELPERS_H
#define TIVEN_UI_HELPERS_H

#include <stdint.h>
#ifndef _WIN32
#include <time.h>
#endif

typedef struct {
  float x0, y0, x1, y1;
} UIFClip;

static inline int ui_clampi(int v, int lo, int hi) {
  if (v < lo)
    return lo;
  if (v > hi)
    return hi;
  return v;
}

static inline float ui_clampf(float v, float lo, float hi) {
  if (v < lo)
    return lo;
  if (v > hi)
    return hi;
  return v;
}

static inline UIFClip ui_fclip_intersect(UIFClip a, UIFClip b) {
  UIFClip r;
  r.x0 = a.x0 > b.x0 ? a.x0 : b.x0;
  r.y0 = a.y0 > b.y0 ? a.y0 : b.y0;
  r.x1 = a.x1 < b.x1 ? a.x1 : b.x1;
  r.y1 = a.y1 < b.y1 ? a.y1 : b.y1;
  return r;
}

static inline void ui_argb_to_vec4(uint32_t c, float out[4]) {
  out[0] = (float)((c >> 16) & 0xFFu) / 255.0f;
  out[1] = (float)((c >> 8) & 0xFFu) / 255.0f;
  out[2] = (float)(c & 0xFFu) / 255.0f;
  out[3] = (float)((c >> 24) & 0xFFu) / 255.0f;
}

static inline uint64_t ui_fnv1a_u32(uint64_t h, uint32_t v) {
  return (h ^ (uint64_t)v) * 1099511628211ULL;
}

#ifndef _WIN32
static inline double ui_now_ms(void) {
  struct timespec ts;
  clock_gettime(CLOCK_MONOTONIC, &ts);
  return (double)ts.tv_sec * 1000.0 + (double)ts.tv_nsec * 1e-6;
}
#endif

#endif /* TIVEN_UI_HELPERS_H */
