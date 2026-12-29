#ifndef TIVEN_WL_STATE_H
#define TIVEN_WL_STATE_H

#include <math.h>
#include <stdint.h>

#ifndef UI_DECOR_AUTO
#define UI_DECOR_AUTO 0
#define UI_DECOR_CSD 1
#define UI_DECOR_SSD 2
#define UI_DECOR_NONE 3
#endif

/* xdg_toplevel::state enum values from xdg-shell protocol */
#define WL_STATE_MAXIMIZED 1u
#define WL_STATE_FULLSCREEN 2u
#define WL_STATE_RESIZING 3u
#define WL_STATE_ACTIVATED 4u
#define WL_STATE_TILED_LEFT 5u
#define WL_STATE_TILED_RIGHT 6u
#define WL_STATE_TILED_TOP 7u
#define WL_STATE_TILED_BOTTOM 8u

typedef struct WlWindowState {
  int width, height;                  /* current logical DIP size */
  int min_w, min_h;                   /* active logical minimum size (>= 1) */
  int max_w, max_h;                   /* active logical maximum size (0 = unconstrained) */
  int user_min_w, user_min_h;         /* user-configured minimum preserved across toggles */
  int user_max_w, user_max_h;         /* user-configured maximum preserved across toggles */
  int resizable;                      /* 1 = resizable, 0 = fixed-size */
  int saved_normal_w, saved_normal_h; /* last normal (non-max/full/tiled) logical size */
  int pending_w, pending_h;
  int has_pending_size;
  int is_maximized;
  int is_fullscreen;
  int is_tiled;
  int is_resizing;
  int pending_maximized;
  int pending_fullscreen;
  int pending_tiled;
  int pending_resizing;
  int decor_mode;
  int is_csd;
  float scale;
  uint32_t scale120;
  float scale_override;
} WlWindowState;

static inline void wl_state_init(WlWindowState *st, int w, int h, int min_w, int min_h,
                                 int decor_mode, float scale_override) {
  if (!st)
    return;
  if (w < 1)
    w = 1;
  if (h < 1)
    h = 1;
  int mw = min_w > 0 ? min_w : 320;
  int mh = min_h > 0 ? min_h : 240;
  if (mw < 1)
    mw = 1;
  if (mh < 1)
    mh = 1;
  if (mw > w)
    mw = w;
  if (mh > h)
    mh = h;

  st->width = w;
  st->height = h;
  st->min_w = mw;
  st->min_h = mh;
  st->max_w = 0;
  st->max_h = 0;
  st->user_min_w = mw;
  st->user_min_h = mh;
  st->user_max_w = 0;
  st->user_max_h = 0;
  st->resizable = 1;
  st->saved_normal_w = w;
  st->saved_normal_h = h;
  st->pending_w = 0;
  st->pending_h = 0;
  st->has_pending_size = 0;
  st->is_maximized = 0;
  st->is_fullscreen = 0;
  st->is_tiled = 0;
  st->is_resizing = 0;
  st->pending_maximized = 0;
  st->pending_fullscreen = 0;
  st->pending_tiled = 0;
  st->pending_resizing = 0;
  st->decor_mode = decor_mode;
  st->is_csd = (decor_mode == UI_DECOR_CSD) ? 1 : 0;
  st->scale_override = scale_override;
  st->scale = scale_override > 0.1f ? scale_override : 1.0f;
  st->scale120 = 0;
}

static inline void wl_state_set_min_size(WlWindowState *st, int min_w, int min_h) {
  if (!st)
    return;
  if (min_w > 0)
    st->user_min_w = min_w;
  if (min_h > 0)
    st->user_min_h = min_h;
  if (st->user_min_w < 1)
    st->user_min_w = 1;
  if (st->user_min_h < 1)
    st->user_min_h = 1;
  if (st->resizable) {
    st->min_w = st->user_min_w;
    st->min_h = st->user_min_h;
  }
}

static inline void wl_state_set_max_size(WlWindowState *st, int max_w, int max_h) {
  if (!st)
    return;
  st->user_max_w = max_w > 0 ? max_w : 0;
  st->user_max_h = max_h > 0 ? max_h : 0;
  if (st->resizable) {
    st->max_w = st->user_max_w;
    st->max_h = st->user_max_h;
  }
}

static inline void wl_state_set_resizable(WlWindowState *st, int resizable) {
  if (!st)
    return;
  int next = resizable ? 1 : 0;
  if (st->resizable == next)
    return;
  st->resizable = next;
  if (!next) {
    st->min_w = st->width > 0 ? st->width : 1;
    st->min_h = st->height > 0 ? st->height : 1;
    st->max_w = st->min_w;
    st->max_h = st->min_h;
    st->is_maximized = 0;
    st->pending_maximized = 0;
  } else {
    st->min_w = st->user_min_w > 0 ? st->user_min_w : (st->width < 320 ? st->width : 320);
    st->min_h = st->user_min_h > 0 ? st->user_min_h : (st->height < 240 ? st->height : 240);
    st->max_w = st->user_max_w;
    st->max_h = st->user_max_h;
  }
}

static inline void wl_state_save_normal_if_unconstrained(WlWindowState *st) {
  if (!st)
    return;
  if (!st->is_maximized && !st->is_fullscreen && !st->is_tiled && st->width > 0 && st->height > 0) {
    st->saved_normal_w = st->width;
    st->saved_normal_h = st->height;
  }
}

static inline void wl_state_on_toplevel_configure(WlWindowState *st, int32_t cfg_w, int32_t cfg_h,
                                                  const uint32_t *states, size_t state_count) {
  if (!st)
    return;
  int maxd = 0, full = 0, tiled = 0, resizing = 0;
  if (states) {
    for (size_t i = 0; i < state_count; i++) {
      uint32_t s = states[i];
      if (s == WL_STATE_MAXIMIZED)
        maxd = 1;
      else if (s == WL_STATE_FULLSCREEN)
        full = 1;
      else if (s == WL_STATE_RESIZING)
        resizing = 1;
      else if (s == WL_STATE_TILED_LEFT || s == WL_STATE_TILED_RIGHT || s == WL_STATE_TILED_TOP ||
               s == WL_STATE_TILED_BOTTOM) {
        tiled = 1;
      }
    }
  }

  if (!st->resizable) {
    st->pending_w = st->width;
    st->pending_h = st->height;
    st->has_pending_size = 1;
    st->pending_maximized = 0;
    st->pending_fullscreen = full;
    st->pending_tiled = 0;
    st->pending_resizing = 0;
    return;
  }

  int was_constrained = st->is_maximized || st->is_fullscreen || st->is_tiled;
  int now_constrained = maxd || full || tiled;

  if (!was_constrained && now_constrained && st->width > 0 && st->height > 0) {
    st->saved_normal_w = st->width;
    st->saved_normal_h = st->height;
  }

  if (cfg_w > 0 && cfg_h > 0) {
    int nw = (int)cfg_w;
    int nh = (int)cfg_h;
    if (!now_constrained) {
      if (nw < st->min_w)
        nw = st->min_w;
      if (nh < st->min_h)
        nh = st->min_h;
      if (st->max_w > 0 && nw > st->max_w)
        nw = st->max_w;
      if (st->max_h > 0 && nh > st->max_h)
        nh = st->max_h;
      st->saved_normal_w = nw;
      st->saved_normal_h = nh;
    }
    st->pending_w = nw;
    st->pending_h = nh;
    st->has_pending_size = 1;
  } else if (!now_constrained && was_constrained && st->saved_normal_w > 0 &&
             st->saved_normal_h > 0) {
    st->pending_w = st->saved_normal_w;
    st->pending_h = st->saved_normal_h;
    st->has_pending_size = 1;
  }

  st->pending_maximized = maxd;
  st->pending_fullscreen = full;
  st->pending_tiled = tiled;
  st->pending_resizing = resizing;
}

static inline void wl_state_on_surface_configure(WlWindowState *st, int *out_geom_w,
                                                 int *out_geom_h) {
  if (!st) {
    if (out_geom_w)
      *out_geom_w = 0;
    if (out_geom_h)
      *out_geom_h = 0;
    return;
  }
  st->is_maximized = st->pending_maximized;
  st->is_fullscreen = st->pending_fullscreen;
  st->is_tiled = st->pending_tiled;
  st->is_resizing = st->pending_resizing;
  if (st->has_pending_size && st->pending_w > 0 && st->pending_h > 0) {
    st->width = st->pending_w;
    st->height = st->pending_h;
  }
  st->has_pending_size = 0;
  st->pending_w = 0;
  st->pending_h = 0;
  if (out_geom_w)
    *out_geom_w = st->width;
  if (out_geom_h)
    *out_geom_h = st->height;
}

static inline void wl_state_on_decor_configure(WlWindowState *st, uint32_t mode) {
  if (!st)
    return;
  if (st->decor_mode == UI_DECOR_NONE) {
    st->is_csd = 0;
  } else if (mode == 1u) {
    st->is_csd = 1;
  } else {
    /* mode 2 = SERVER_SIDE (e.g. KDE KWin SSD) */
    st->is_csd = 0;
  }
}

static inline void wl_state_phys_dims(const WlWindowState *st, int *out_pw, int *out_ph) {
  if (!st) {
    if (out_pw)
      *out_pw = 1;
    if (out_ph)
      *out_ph = 1;
    return;
  }
  int lw = st->width < 1 ? 1 : st->width;
  int lh = st->height < 1 ? 1 : st->height;
  int pw, ph;
  if (st->scale_override <= 0.1f && st->scale120 > 0) {
    pw = (lw * (int)st->scale120 + 60) / 120;
    ph = (lh * (int)st->scale120 + 60) / 120;
  } else {
    float sc = st->scale > 0.1f ? st->scale : 1.0f;
    pw = (int)roundf((float)lw * sc);
    ph = (int)roundf((float)lh * sc);
  }
  if (pw < 1)
    pw = 1;
  if (ph < 1)
    ph = 1;
  if (out_pw)
    *out_pw = pw;
  if (out_ph)
    *out_ph = ph;
}

static inline int wl_state_content_top(const WlWindowState *st, int csd_bar_h) {
  return (st && st->is_csd) ? csd_bar_h : 0;
}

#endif /* TIVEN_WL_STATE_H */
