#if defined(__linux__) && !defined(__ANDROID__)
#ifndef _GNU_SOURCE
#define _GNU_SOURCE
#endif
#include "../common/ui_common.h"

#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <poll.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ioctl.h>
#include <sys/mman.h>
#include <sys/time.h>
#include <time.h>
#include <unistd.h>

/* Minimal libdrm ABI definitions loaded via dlopen. */
#define DRM_DISPLAY_MODE_LEN 32
#define DRM_MODE_CONNECTED 1
#define DRM_MODE_TYPE_PREFERRED (1u << 3)
#define DRM_MODE_PAGE_FLIP_EVENT 0x01

typedef struct {
  uint16_t x1;
  uint16_t y1;
  uint16_t x2;
  uint16_t y2;
} DrmClipRect;

#define DRM_IOCTL_BASE 'd'
#define DRM_IOCTL_MODE_CREATE_DUMB _IOWR(DRM_IOCTL_BASE, 0xB2, DrmCreateDumb)
#define DRM_IOCTL_MODE_MAP_DUMB _IOWR(DRM_IOCTL_BASE, 0xB3, DrmMapDumb)
#define DRM_IOCTL_MODE_DESTROY_DUMB _IOWR(DRM_IOCTL_BASE, 0xB4, DrmDestroyDumb)

typedef struct {
  uint32_t height;
  uint32_t width;
  uint32_t bpp;
  uint32_t flags;
  uint32_t handle;
  uint32_t pitch;
  uint64_t size;
} DrmCreateDumb;

typedef struct {
  uint32_t handle;
  uint32_t pad;
  uint64_t offset;
} DrmMapDumb;

typedef struct {
  uint32_t handle;
} DrmDestroyDumb;

typedef struct {
  uint32_t clock;
  uint16_t hdisplay, hsync_start, hsync_end, htotal, hskew;
  uint16_t vdisplay, vsync_start, vsync_end, vtotal, vscan;
  uint32_t vrefresh;
  uint32_t flags;
  uint32_t type;
  char name[DRM_DISPLAY_MODE_LEN];
} DrmModeInfo;

typedef struct {
  int count_fbs;
  uint32_t *fbs;
  int count_crtcs;
  uint32_t *crtcs;
  int count_connectors;
  uint32_t *connectors;
  int count_encoders;
  uint32_t *encoders;
  uint32_t min_width, max_width;
  uint32_t min_height, max_height;
} DrmModeRes;

typedef struct {
  uint32_t connector_id;
  uint32_t encoder_id;
  uint32_t connector_type;
  uint32_t connector_type_id;
  int connection;
  uint32_t mmWidth, mmHeight;
  int subpixel;
  int count_modes;
  DrmModeInfo *modes;
  int count_props;
  uint32_t *props;
  uint64_t *prop_values;
  int count_encoders;
  uint32_t *encoders;
} DrmModeConnector;

typedef struct {
  uint32_t encoder_id;
  uint32_t encoder_type;
  uint32_t crtc_id;
  uint32_t possible_crtcs;
  uint32_t possible_clones;
} DrmModeEncoder;

typedef struct {
  uint32_t crtc_id;
  uint32_t buffer_id;
  uint32_t x, y;
  uint32_t width, height;
  int mode_valid;
  DrmModeInfo mode;
  int gamma_size;
} DrmModeCrtc;

typedef struct {
  int version;
  void (*vblank_handler)(int fd, unsigned int seq, unsigned int sec, unsigned int usec, void *data);
  void (*page_flip_handler)(int fd, unsigned int seq, unsigned int sec, unsigned int usec,
                            void *data);
} DrmEventContext;

/* Minimal Linux evdev ABI definitions. */
struct drm_ev_event {
  struct timeval time;
  uint16_t type;
  uint16_t code;
  int32_t value;
};

#define EV_SYN_TYPE 0x00
#define EV_KEY_TYPE 0x01
#define EV_REL_TYPE 0x02
#define EV_ABS_TYPE 0x03

#define SYN_REPORT_CODE 0x00

#define REL_X_CODE 0x00
#define REL_Y_CODE 0x01
#define REL_WHEEL_CODE 0x08

#define ABS_X_CODE 0x00
#define ABS_Y_CODE 0x01
#define ABS_MT_POSITION_X_CODE 0x35
#define ABS_MT_POSITION_Y_CODE 0x36

#define BTN_LEFT_CODE 0x110
#define BTN_RIGHT_CODE 0x111
#define BTN_MIDDLE_CODE 0x112
#define BTN_TOUCH_CODE 0x14A

struct drm_ev_absinfo {
  int32_t value;
  int32_t minimum;
  int32_t maximum;
  int32_t fuzz;
  int32_t flat;
  int32_t resolution;
};

#define DRM_EVIOCGBIT(ev, len) _IOC(_IOC_READ, 'E', 0x20 + (ev), (len))
#define DRM_EVIOCGABS(abs) _IOR('E', 0x40 + (abs), struct drm_ev_absinfo)

#define DRM_MAX_INPUT_FDS 32

typedef struct {
  int x1;
  int y1;
  int x2;
  int y2;
} DrmRect;

typedef struct {
  int fd;
  int has_rel;
  int has_abs;
  int32_t abs_min_x, abs_max_x;
  int32_t abs_min_y, abs_max_y;
  int has_mt_abs;
  int32_t mt_min_x, mt_max_x;
  int32_t mt_min_y, mt_max_y;
  int abs_dirty_x, abs_dirty_y;
  int32_t abs_val_x, abs_val_y;
  int mt_dirty_x, mt_dirty_y;
  int32_t mt_val_x, mt_val_y;
} DrmInputDev;

typedef struct {
  uint32_t width;
  uint32_t height;
  uint32_t pitch;
  uint64_t size;
  uint32_t handle;
  uint32_t fb_id;
  uint8_t *map;
  int has_cursor;
  int cur_x;
  int cur_y;
} DrmDumbBuf;

typedef struct DrmBackend {
  void *drm_lib;
  int fd;
  int vsync;
  int width;
  int height;
  int front;
  int first_frame;
  int flip_pending;
  int page_flip_disabled;
  int should_close;
  DrmRect buf_dirty[2];
  int last_cur_x, last_cur_y, has_last_cur;
  int debug_log, debug_events_left;
  uint32_t conn_id;
  uint32_t crtc_id;
  DrmModeInfo mode;
  DrmModeCrtc *saved_crtc;
  DrmDumbBuf bufs[2];
  CpuRenderer *cpu;

  DrmInputDev inputs[DRM_MAX_INPUT_FDS];
  int input_count;
  int mouse_x, mouse_y, mouse_down, clicked, right_clicked, scroll_y;
  int key_pressed, mods;
  int text_len;
  char text_utf8[32];
  char detail[160];

  DrmModeRes *(*drmModeGetResources)(int fd);
  void (*drmModeFreeResources)(DrmModeRes *ptr);
  DrmModeConnector *(*drmModeGetConnector)(int fd, uint32_t connector_id);
  void (*drmModeFreeConnector)(DrmModeConnector *ptr);
  DrmModeEncoder *(*drmModeGetEncoder)(int fd, uint32_t encoder_id);
  void (*drmModeFreeEncoder)(DrmModeEncoder *ptr);
  DrmModeCrtc *(*drmModeGetCrtc)(int fd, uint32_t crtc_id);
  void (*drmModeFreeCrtc)(DrmModeCrtc *ptr);
  int (*drmModeAddFB)(int fd, uint32_t w, uint32_t h, uint8_t depth, uint8_t bpp, uint32_t pitch,
                      uint32_t bo_handle, uint32_t *buf_id);
  int (*drmModeRmFB)(int fd, uint32_t buffer_id);
  int (*drmModeSetCrtc)(int fd, uint32_t crtc_id, uint32_t fb_id, uint32_t x, uint32_t y,
                        uint32_t *connectors, int count, DrmModeInfo *mode);
  int (*drmModePageFlip)(int fd, uint32_t crtc_id, uint32_t fb_id, uint32_t flags, void *user_data);
  int (*drmModeDirtyFB)(int fd, uint32_t bufferId, DrmClipRect *clips, uint32_t num_clips);
  int (*drmHandleEvent)(int fd, DrmEventContext *evctx);
} DrmBackend;

static inline double drm_now_ms(void) {
  struct timespec ts;
  clock_gettime(CLOCK_MONOTONIC, &ts);
  return (double)ts.tv_sec * 1000.0 + (double)ts.tv_nsec * 1e-6;
}

static void on_drm_page_flip(int fd, unsigned int seq, unsigned int sec, unsigned int usec,
                             void *data) {
  (void)fd;
  (void)seq;
  (void)sec;
  (void)usec;
  int *pending = (int *)data;
  if (pending)
    *pending = 0;
}

static int drm_create_dumb_buf(DrmBackend *d, DrmDumbBuf *b, uint32_t w, uint32_t h) {
  memset(b, 0, sizeof(*b));
  DrmCreateDumb creq;
  memset(&creq, 0, sizeof(creq));
  creq.width = w;
  creq.height = h;
  creq.bpp = 32;
  if (ioctl(d->fd, DRM_IOCTL_MODE_CREATE_DUMB, &creq) < 0)
    return -1;

  b->width = w;
  b->height = h;
  b->pitch = creq.pitch;
  b->size = creq.size;
  b->handle = creq.handle;

  if (d->drmModeAddFB(d->fd, w, h, 24, 32, b->pitch, b->handle, &b->fb_id) != 0) {
    DrmDestroyDumb dreq = {.handle = b->handle};
    ioctl(d->fd, DRM_IOCTL_MODE_DESTROY_DUMB, &dreq);
    memset(b, 0, sizeof(*b));
    return -1;
  }

  DrmMapDumb mreq;
  memset(&mreq, 0, sizeof(mreq));
  mreq.handle = b->handle;
  if (ioctl(d->fd, DRM_IOCTL_MODE_MAP_DUMB, &mreq) < 0) {
    d->drmModeRmFB(d->fd, b->fb_id);
    DrmDestroyDumb dreq = {.handle = b->handle};
    ioctl(d->fd, DRM_IOCTL_MODE_DESTROY_DUMB, &dreq);
    memset(b, 0, sizeof(*b));
    return -1;
  }

  b->map = (uint8_t *)mmap(0, (size_t)b->size, PROT_READ | PROT_WRITE, MAP_SHARED, d->fd,
                           (off_t)mreq.offset);
  if (b->map == MAP_FAILED) {
    b->map = NULL;
    d->drmModeRmFB(d->fd, b->fb_id);
    DrmDestroyDumb dreq = {.handle = b->handle};
    ioctl(d->fd, DRM_IOCTL_MODE_DESTROY_DUMB, &dreq);
    memset(b, 0, sizeof(*b));
    return -1;
  }
  memset(b->map, 0, (size_t)b->size);
  return 0;
}

static void drm_destroy_dumb_buf(DrmBackend *d, DrmDumbBuf *b) {
  if (!b->handle)
    return;
  if (b->map) {
    munmap(b->map, (size_t)b->size);
    b->map = NULL;
  }
  if (b->fb_id && d->drmModeRmFB) {
    d->drmModeRmFB(d->fd, b->fb_id);
    b->fb_id = 0;
  }
  DrmDestroyDumb dreq = {.handle = b->handle};
  ioctl(d->fd, DRM_IOCTL_MODE_DESTROY_DUMB, &dreq);
  b->handle = 0;
}

static inline int drm_test_bit(const uint8_t *bits, int bit) {
  return (bits[bit >> 3] & (1u << (bit & 7))) != 0;
}

static int drm_scale_abs(int32_t val, int32_t lo, int32_t hi, int dim) {
  if (hi <= lo || dim <= 1)
    return 0;
  if (val < lo)
    val = lo;
  if (val > hi)
    val = hi;
  return (int)(((int64_t)(val - lo) * (int64_t)(dim - 1)) / (int64_t)(hi - lo));
}

static void drm_commit_abs(DrmBackend *d, DrmInputDev *dev, int dev_idx) {
  int moved = 0;
  if (dev->has_abs && (dev->abs_dirty_x || dev->abs_dirty_y)) {
    if (dev->abs_dirty_x) {
      int nx = drm_scale_abs(dev->abs_val_x, dev->abs_min_x, dev->abs_max_x, d->width);
      if (nx != d->mouse_x) {
        d->mouse_x = nx;
        moved = 1;
      }
      dev->abs_dirty_x = 0;
    }
    if (dev->abs_dirty_y) {
      int ny = drm_scale_abs(dev->abs_val_y, dev->abs_min_y, dev->abs_max_y, d->height);
      if (ny != d->mouse_y) {
        d->mouse_y = ny;
        moved = 1;
      }
      dev->abs_dirty_y = 0;
    }
    dev->mt_dirty_x = 0;
    dev->mt_dirty_y = 0;
    if (moved && d->debug_log && d->debug_events_left > 0) {
      fprintf(stderr, "[tiven-drm] abs dev=%d mouse=(%d,%d)\n", dev_idx, d->mouse_x, d->mouse_y);
      d->debug_events_left--;
    }
    return;
  }
  if (dev->has_mt_abs && (dev->mt_dirty_x || dev->mt_dirty_y)) {
    if (dev->mt_dirty_x) {
      int nx = drm_scale_abs(dev->mt_val_x, dev->mt_min_x, dev->mt_max_x, d->width);
      if (nx != d->mouse_x) {
        d->mouse_x = nx;
        moved = 1;
      }
      dev->mt_dirty_x = 0;
    }
    if (dev->mt_dirty_y) {
      int ny = drm_scale_abs(dev->mt_val_y, dev->mt_min_y, dev->mt_max_y, d->height);
      if (ny != d->mouse_y) {
        d->mouse_y = ny;
        moved = 1;
      }
      dev->mt_dirty_y = 0;
    }
    if (moved && d->debug_log && d->debug_events_left > 0) {
      fprintf(stderr, "[tiven-drm] mt dev=%d mouse=(%d,%d)\n", dev_idx, d->mouse_x, d->mouse_y);
      d->debug_events_left--;
    }
  }
}

static void drm_open_evdev(DrmBackend *d) {
  d->input_count = 0;
  for (int i = 0; i < 64 && d->input_count < DRM_MAX_INPUT_FDS; i++) {
    char path[32];
    snprintf(path, sizeof(path), "/dev/input/event%d", i);
    int fd = open(path, O_RDONLY | O_NONBLOCK | O_CLOEXEC);
    if (fd < 0)
      continue;

    int dev_idx = d->input_count;
    DrmInputDev *dev = &d->inputs[d->input_count++];
    memset(dev, 0, sizeof(*dev));
    dev->fd = fd;

    uint8_t ev_bits[4] = {0};
    if (ioctl(fd, DRM_EVIOCGBIT(0, sizeof(ev_bits)), ev_bits) >= 0) {
      dev->has_rel = drm_test_bit(ev_bits, EV_REL_TYPE);
      if (drm_test_bit(ev_bits, EV_ABS_TYPE)) {
        uint8_t abs_bits[8] = {0};
        if (ioctl(fd, DRM_EVIOCGBIT(EV_ABS_TYPE, sizeof(abs_bits)), abs_bits) >= 0) {
          if (drm_test_bit(abs_bits, ABS_X_CODE) && drm_test_bit(abs_bits, ABS_Y_CODE)) {
            struct drm_ev_absinfo ax, ay;
            memset(&ax, 0, sizeof(ax));
            memset(&ay, 0, sizeof(ay));
            if (ioctl(fd, DRM_EVIOCGABS(ABS_X_CODE), &ax) >= 0 &&
                ioctl(fd, DRM_EVIOCGABS(ABS_Y_CODE), &ay) >= 0 && ax.maximum > ax.minimum &&
                ay.maximum > ay.minimum) {
              dev->has_abs = 1;
              dev->abs_min_x = ax.minimum;
              dev->abs_max_x = ax.maximum;
              dev->abs_min_y = ay.minimum;
              dev->abs_max_y = ay.maximum;
            }
          }
          if (drm_test_bit(abs_bits, ABS_MT_POSITION_X_CODE) &&
              drm_test_bit(abs_bits, ABS_MT_POSITION_Y_CODE)) {
            struct drm_ev_absinfo mx, my;
            memset(&mx, 0, sizeof(mx));
            memset(&my, 0, sizeof(my));
            if (ioctl(fd, DRM_EVIOCGABS(ABS_MT_POSITION_X_CODE), &mx) >= 0 &&
                ioctl(fd, DRM_EVIOCGABS(ABS_MT_POSITION_Y_CODE), &my) >= 0 &&
                mx.maximum > mx.minimum && my.maximum > my.minimum) {
              dev->has_mt_abs = 1;
              dev->mt_min_x = mx.minimum;
              dev->mt_max_x = mx.maximum;
              dev->mt_min_y = my.minimum;
              dev->mt_max_y = my.maximum;
            }
          }
        }
      }
    }
    if (d->debug_log) {
      fprintf(stderr,
              "[tiven-drm] evdev[%d] %s: rel=%d abs=%d [%d..%d, %d..%d] mt=%d [%d..%d, %d..%d]\n",
              dev_idx, path, dev->has_rel, dev->has_abs, dev->abs_min_x, dev->abs_max_x,
              dev->abs_min_y, dev->abs_max_y, dev->has_mt_abs, dev->mt_min_x, dev->mt_max_x,
              dev->mt_min_y, dev->mt_max_y);
    }
  }
}

static void drm_copy_rect_xrgb(DrmDumbBuf *dst, const uint32_t *src, int src_stride_px, int x,
                               int y, int w, int h) {
  if (!dst->map || !src || w <= 0 || h <= 0)
    return;
  if (x < 0) {
    w += x;
    x = 0;
  }
  if (y < 0) {
    h += y;
    y = 0;
  }
  if (x + w > (int)dst->width)
    w = (int)dst->width - x;
  if (y + h > (int)dst->height)
    h = (int)dst->height - y;
  if (w <= 0 || h <= 0)
    return;
  for (int row = y; row < y + h; row++) {
    uint32_t *drow = (uint32_t *)(dst->map + (size_t)row * (size_t)dst->pitch) + x;
    const uint32_t *srow = src + (size_t)row * (size_t)src_stride_px + x;
    for (int col = 0; col < w; col++) {
      drow[col] = srow[col] & 0x00FFFFFFu;
    }
  }
}

/* 12x16 software arrow cursor ('.' transparent, 'B' dark border, 'W' white fill). */
static const char *k_cursor_sprite[16] = {
    "B           ", "BB          ", "BWB         ", "BWWB        ", "BWWWB       ", "BWWWWB      ",
    "BWWWWWB     ", "BWWWWWWB    ", "BWWWWWWWB   ", "BWWWWWWWWB  ", "BWWWWBBBBBB ", "BWWBWWB     ",
    "BWB BWWB    ", "BB  BWWB    ", "B    BWWB   ", "     BBB    ",
};

static void drm_draw_cursor(DrmDumbBuf *dst, int cx, int cy) {
  if (!dst->map)
    return;
  for (int sy = 0; sy < 16; sy++) {
    int py = cy + sy;
    if (py < 0 || py >= (int)dst->height)
      continue;
    uint32_t *drow = (uint32_t *)(dst->map + (size_t)py * (size_t)dst->pitch);
    const char *line = k_cursor_sprite[sy];
    for (int sx = 0; sx < 12; sx++) {
      int px = cx + sx;
      if (px < 0 || px >= (int)dst->width)
        continue;
      if (line[sx] == 'B') {
        drow[px] = 0x00111214u;
      } else if (line[sx] == 'W') {
        drow[px] = 0x00F4F5F7u;
      }
    }
  }
  dst->has_cursor = 1;
  dst->cur_x = cx;
  dst->cur_y = cy;
}

static void drm_rect_union(int *x1, int *y1, int *x2, int *y2, int rx, int ry, int rw, int rh) {
  if (rw <= 0 || rh <= 0)
    return;
  int nx1 = rx;
  int ny1 = ry;
  int nx2 = rx + rw;
  int ny2 = ry + rh;
  if (*x2 <= *x1 || *y2 <= *y1) {
    *x1 = nx1;
    *y1 = ny1;
    *x2 = nx2;
    *y2 = ny2;
    return;
  }
  if (nx1 < *x1)
    *x1 = nx1;
  if (ny1 < *y1)
    *y1 = ny1;
  if (nx2 > *x2)
    *x2 = nx2;
  if (ny2 > *y2)
    *y2 = ny2;
}

static inline void drm_rect_union_r(DrmRect *r, int rx, int ry, int rw, int rh) {
  drm_rect_union(&r->x1, &r->y1, &r->x2, &r->y2, rx, ry, rw, rh);
}

static void drm_dirty_fb(DrmBackend *d, uint32_t fb_id, int x, int y, int w, int h) {
  if (!d->drmModeDirtyFB || w <= 0 || h <= 0)
    return;
  int x1 = x < 0 ? 0 : x;
  int y1 = y < 0 ? 0 : y;
  int x2 = x + w;
  int y2 = y + h;
  if (x2 > d->width)
    x2 = d->width;
  if (y2 > d->height)
    y2 = d->height;
  if (x2 <= x1 || y2 <= y1)
    return;
  DrmClipRect clip = {
      .x1 = (uint16_t)x1,
      .y1 = (uint16_t)y1,
      .x2 = (uint16_t)x2,
      .y2 = (uint16_t)y2,
  };
  (void)d->drmModeDirtyFB(d->fd, fb_id, &clip, 1);
}

static uint32_t drm_pick_crtc(DrmBackend *d, int fd, const DrmModeRes *res,
                              const DrmModeConnector *conn) {
  if (conn->encoder_id) {
    DrmModeEncoder *enc = d->drmModeGetEncoder(fd, conn->encoder_id);
    if (enc) {
      uint32_t cid = enc->crtc_id;
      d->drmModeFreeEncoder(enc);
      if (cid)
        return cid;
    }
  }
  for (int ei = 0; ei < conn->count_encoders; ei++) {
    DrmModeEncoder *enc = d->drmModeGetEncoder(fd, conn->encoders[ei]);
    if (!enc)
      continue;
    uint32_t cid = enc->crtc_id;
    uint32_t possible = enc->possible_crtcs;
    d->drmModeFreeEncoder(enc);
    if (cid)
      return cid;
    for (int ci = 0; ci < res->count_crtcs && ci < 32; ci++) {
      if (possible & (1u << ci))
        return res->crtcs[ci];
    }
  }
  return (res->count_crtcs > 0) ? res->crtcs[0] : 0;
}

static DrmModeInfo drm_pick_mode(const DrmModeConnector *conn) {
  for (int m = 0; m < conn->count_modes; m++) {
    if (conn->modes[m].type & DRM_MODE_TYPE_PREFERRED) {
      return conn->modes[m];
    }
  }
  return conn->modes[0];
}

DrmBackend *drm_backend_open(int req_w, int req_h, int threads, int vsync, char *err, int err_len) {
  (void)req_w;
  (void)req_h;
  DrmBackend *d = (DrmBackend *)calloc(1, sizeof(DrmBackend));
  if (!d)
    return NULL;
  d->fd = -1;
  d->vsync = vsync ? 1 : 0;
  const char *dbg = getenv("TIVEN_DRM_DEBUG");
  if (dbg && dbg[0] != '\0' && dbg[0] != '0') {
    d->debug_log = 1;
    d->debug_events_left = 32;
  }

  d->drm_lib = dlopen("libdrm.so.2", RTLD_LAZY | RTLD_LOCAL);
  if (!d->drm_lib) {
    snprintf(err, (size_t)err_len, "libdrm.so.2 not found");
    free(d);
    return NULL;
  }
  d->drmModeGetResources = dlsym(d->drm_lib, "drmModeGetResources");
  d->drmModeFreeResources = dlsym(d->drm_lib, "drmModeFreeResources");
  d->drmModeGetConnector = dlsym(d->drm_lib, "drmModeGetConnector");
  d->drmModeFreeConnector = dlsym(d->drm_lib, "drmModeFreeConnector");
  d->drmModeGetEncoder = dlsym(d->drm_lib, "drmModeGetEncoder");
  d->drmModeFreeEncoder = dlsym(d->drm_lib, "drmModeFreeEncoder");
  d->drmModeGetCrtc = dlsym(d->drm_lib, "drmModeGetCrtc");
  d->drmModeFreeCrtc = dlsym(d->drm_lib, "drmModeFreeCrtc");
  d->drmModeAddFB = dlsym(d->drm_lib, "drmModeAddFB");
  d->drmModeRmFB = dlsym(d->drm_lib, "drmModeRmFB");
  d->drmModeSetCrtc = dlsym(d->drm_lib, "drmModeSetCrtc");
  d->drmModePageFlip = dlsym(d->drm_lib, "drmModePageFlip");
  d->drmModeDirtyFB = dlsym(d->drm_lib, "drmModeDirtyFB");
  d->drmHandleEvent = dlsym(d->drm_lib, "drmHandleEvent");

  if (!d->drmModeGetResources || !d->drmModeGetConnector || !d->drmModeGetEncoder ||
      !d->drmModeAddFB || !d->drmModeSetCrtc || !d->drmModeGetCrtc) {
    snprintf(err, (size_t)err_len, "libdrm.so.2 missing required KMS symbols");
    dlclose(d->drm_lib);
    free(d);
    return NULL;
  }
  d->page_flip_disabled = (!d->drmModePageFlip || !d->drmHandleEvent) ? 1 : 0;

  int last_errno = 0;
  for (int ci = 0; ci < 8; ci++) {
    char dev[32];
    snprintf(dev, sizeof(dev), "/dev/dri/card%d", ci);
    int fd = open(dev, O_RDWR | O_CLOEXEC);
    if (fd < 0) {
      last_errno = errno;
      continue;
    }
    DrmModeRes *res = d->drmModeGetResources(fd);
    if (!res) {
      last_errno = errno;
      close(fd);
      continue;
    }
    DrmModeConnector *chosen = NULL;
    uint32_t crtc_id = 0;
    for (int i = 0; i < res->count_connectors; i++) {
      DrmModeConnector *conn = d->drmModeGetConnector(fd, res->connectors[i]);
      if (!conn)
        continue;
      if (conn->connection == DRM_MODE_CONNECTED && conn->count_modes > 0) {
        uint32_t cand_crtc = drm_pick_crtc(d, fd, res, conn);
        if (cand_crtc) {
          chosen = conn;
          crtc_id = cand_crtc;
          break;
        }
      }
      d->drmModeFreeConnector(conn);
    }
    if (!chosen) {
      d->drmModeFreeResources(res);
      close(fd);
      continue;
    }
    d->fd = fd;
    d->conn_id = chosen->connector_id;
    d->crtc_id = crtc_id;
    d->mode = drm_pick_mode(chosen);
    d->width = (int)d->mode.hdisplay;
    d->height = (int)d->mode.vdisplay;
    d->drmModeFreeConnector(chosen);
    d->drmModeFreeResources(res);
    break;
  }

  if (d->fd < 0) {
    snprintf(err, (size_t)err_len,
             "DRM/KMS unavailable (errno=%d; requires TTY DRM master and /dev/dri/card* access)",
             last_errno);
    dlclose(d->drm_lib);
    free(d);
    return NULL;
  }

  d->saved_crtc = d->drmModeGetCrtc(d->fd, d->crtc_id);
  if (drm_create_dumb_buf(d, &d->bufs[0], (uint32_t)d->width, (uint32_t)d->height) != 0 ||
      drm_create_dumb_buf(d, &d->bufs[1], (uint32_t)d->width, (uint32_t)d->height) != 0) {
    snprintf(err, (size_t)err_len, "failed to create DRM dumb buffers (%dx%d)", d->width,
             d->height);
    drm_destroy_dumb_buf(d, &d->bufs[0]);
    drm_destroy_dumb_buf(d, &d->bufs[1]);
    if (d->saved_crtc)
      d->drmModeFreeCrtc(d->saved_crtc);
    close(d->fd);
    dlclose(d->drm_lib);
    free(d);
    return NULL;
  }

  if (d->drmModeSetCrtc(d->fd, d->crtc_id, d->bufs[0].fb_id, 0, 0, &d->conn_id, 1, &d->mode) != 0) {
    snprintf(err, (size_t)err_len,
             "drmModeSetCrtc failed (errno=%d; compositor may hold DRM master)", errno);
    drm_destroy_dumb_buf(d, &d->bufs[0]);
    drm_destroy_dumb_buf(d, &d->bufs[1]);
    if (d->saved_crtc)
      d->drmModeFreeCrtc(d->saved_crtc);
    close(d->fd);
    dlclose(d->drm_lib);
    free(d);
    return NULL;
  }

  d->cpu = cpu_renderer_create(d->width, d->height, threads);
  if (!d->cpu) {
    snprintf(err, (size_t)err_len, "failed to initialize CPU renderer for DRM");
    if (d->saved_crtc) {
      d->drmModeSetCrtc(d->fd, d->saved_crtc->crtc_id, d->saved_crtc->buffer_id, d->saved_crtc->x,
                        d->saved_crtc->y, &d->conn_id, 1, &d->saved_crtc->mode);
      d->drmModeFreeCrtc(d->saved_crtc);
    }
    drm_destroy_dumb_buf(d, &d->bufs[0]);
    drm_destroy_dumb_buf(d, &d->bufs[1]);
    close(d->fd);
    dlclose(d->drm_lib);
    free(d);
    return NULL;
  }

  d->mouse_x = d->width / 2;
  d->mouse_y = d->height / 2;
  d->first_frame = 1;
  d->buf_dirty[0] = (DrmRect){0, 0, d->width, d->height};
  d->buf_dirty[1] = (DrmRect){0, 0, d->width, d->height};
  drm_open_evdev(d);
  if (d->debug_log) {
    fprintf(stderr,
            "[tiven-drm] open %dx%d conn=%u crtc=%u page_flip_disabled=%d dirty_fb=%d evdev=%d\n",
            d->width, d->height, d->conn_id, d->crtc_id, d->page_flip_disabled,
            d->drmModeDirtyFB ? 1 : 0, d->input_count);
  }
  snprintf(d->detail, sizeof(d->detail), "DRM/KMS dumb %dx%d (64x32 tiles, %dT SIMD, %d evdev)",
           d->width, d->height, threads, d->input_count);
  return d;
}

static void drm_handle_evdev_key(DrmBackend *d, uint16_t code, int32_t val) {
  if (code == BTN_LEFT_CODE || code == BTN_TOUCH_CODE) {
    if (val == 1)
      d->mouse_down = 1;
    else if (val == 0) {
      if (d->mouse_down)
        d->clicked = 1;
      d->mouse_down = 0;
    }
    return;
  }
  if (code == BTN_RIGHT_CODE) {
    if (val == 1)
      d->right_clicked = 1;
    return;
  }
  if (code == BTN_MIDDLE_CODE) {
    return;
  }
  if (code == 42 || code == 54) {
    if (val)
      d->mods |= UI_MOD_SHIFT;
    else
      d->mods &= ~UI_MOD_SHIFT;
    return;
  }
  if (code == 29 || code == 97) {
    if (val)
      d->mods |= UI_MOD_CTRL;
    else
      d->mods &= ~UI_MOD_CTRL;
    return;
  }
  if (code == 56 || code == 100) {
    if (val)
      d->mods |= UI_MOD_ALT;
    else
      d->mods &= ~UI_MOD_ALT;
    return;
  }
  if (val != 1 && val != 2)
    return;

  switch (code) {
  case 1:
    d->key_pressed = UI_KEY_ESC;
    break;
  case 14:
    d->key_pressed = UI_KEY_BACKSPACE;
    break;
  case 15:
    d->key_pressed = UI_KEY_TAB;
    break;
  case 28:
    d->key_pressed = UI_KEY_ENTER;
    break;
  case 103:
    d->key_pressed = UI_KEY_UP;
    break;
  case 108:
    d->key_pressed = UI_KEY_DOWN;
    break;
  case 105:
    d->key_pressed = UI_KEY_LEFT;
    break;
  case 106:
    d->key_pressed = UI_KEY_RIGHT;
    break;
  case 88:
    d->key_pressed = UI_KEY_F12;
    break;
  default: {
    static const char lower[58] = {
        [2] = '1',  [3] = '2',  [4] = '3',  [5] = '4',  [6] = '5',  [7] = '6',  [8] = '7',
        [9] = '8',  [10] = '9', [11] = '0', [12] = '-', [13] = '=', [16] = 'q', [17] = 'w',
        [18] = 'e', [19] = 'r', [20] = 't', [21] = 'y', [22] = 'u', [23] = 'i', [24] = 'o',
        [25] = 'p', [30] = 'a', [31] = 's', [32] = 'd', [33] = 'f', [34] = 'g', [35] = 'h',
        [36] = 'j', [37] = 'k', [38] = 'l', [44] = 'z', [45] = 'x', [46] = 'c', [47] = 'v',
        [48] = 'b', [49] = 'n', [50] = 'm', [51] = ',', [52] = '.', [53] = '/', [57] = ' ',
    };
    static const char upper[58] = {
        [2] = '!',  [3] = '@',  [4] = '#',  [5] = '$',  [6] = '%',  [7] = '^',  [8] = '&',
        [9] = '*',  [10] = '(', [11] = ')', [12] = '_', [13] = '+', [16] = 'Q', [17] = 'W',
        [18] = 'E', [19] = 'R', [20] = 'T', [21] = 'Y', [22] = 'U', [23] = 'I', [24] = 'O',
        [25] = 'P', [30] = 'A', [31] = 'S', [32] = 'D', [33] = 'F', [34] = 'G', [35] = 'H',
        [36] = 'J', [37] = 'K', [38] = 'L', [44] = 'Z', [45] = 'X', [46] = 'C', [47] = 'V',
        [48] = 'B', [49] = 'N', [50] = 'M', [51] = '<', [52] = '>', [53] = '?', [57] = ' ',
    };
    if (code < 58) {
      char ch = (d->mods & UI_MOD_SHIFT) ? upper[code] : lower[code];
      if (ch) {
        if (d->mods & UI_MOD_CTRL) {
          d->key_pressed = (int)ch;
        } else if (d->text_len < (int)sizeof(d->text_utf8) - 1) {
          d->text_utf8[d->text_len++] = ch;
          d->text_utf8[d->text_len] = '\0';
        }
      }
    }
    break;
  }
  }
}

void drm_backend_poll(DrmBackend *d, UIInputState *out) {
  if (!d || !out)
    return;
  struct drm_ev_event evs[32];
  for (int i = 0; i < d->input_count; i++) {
    DrmInputDev *dev = &d->inputs[i];
    for (;;) {
      ssize_t n = read(dev->fd, evs, sizeof(evs));
      if (n <= 0)
        break;
      int cnt = (int)(n / (ssize_t)sizeof(struct drm_ev_event));
      for (int k = 0; k < cnt; k++) {
        if (evs[k].type == EV_REL_TYPE) {
          if (evs[k].code == REL_X_CODE) {
            d->mouse_x += evs[k].value;
            if (evs[k].value && d->debug_log && d->debug_events_left > 0) {
              fprintf(stderr, "[tiven-drm] rel dev=%d dx=%d mouse=(%d,%d)\n", i, evs[k].value,
                      d->mouse_x, d->mouse_y);
              d->debug_events_left--;
            }
          } else if (evs[k].code == REL_Y_CODE) {
            d->mouse_y += evs[k].value;
            if (evs[k].value && d->debug_log && d->debug_events_left > 0) {
              fprintf(stderr, "[tiven-drm] rel dev=%d dy=%d mouse=(%d,%d)\n", i, evs[k].value,
                      d->mouse_x, d->mouse_y);
              d->debug_events_left--;
            }
          } else if (evs[k].code == REL_WHEEL_CODE)
            d->scroll_y -= evs[k].value * 44;
        } else if (evs[k].type == EV_ABS_TYPE) {
          if (evs[k].code == ABS_X_CODE && dev->has_abs) {
            dev->abs_val_x = evs[k].value;
            dev->abs_dirty_x = 1;
          } else if (evs[k].code == ABS_Y_CODE && dev->has_abs) {
            dev->abs_val_y = evs[k].value;
            dev->abs_dirty_y = 1;
          } else if (evs[k].code == ABS_MT_POSITION_X_CODE && dev->has_mt_abs) {
            dev->mt_val_x = evs[k].value;
            dev->mt_dirty_x = 1;
          } else if (evs[k].code == ABS_MT_POSITION_Y_CODE && dev->has_mt_abs) {
            dev->mt_val_y = evs[k].value;
            dev->mt_dirty_y = 1;
          }
        } else if (evs[k].type == EV_SYN_TYPE && evs[k].code == SYN_REPORT_CODE) {
          drm_commit_abs(d, dev, i);
        } else if (evs[k].type == EV_KEY_TYPE) {
          int is_btn = (evs[k].code == BTN_LEFT_CODE || evs[k].code == BTN_RIGHT_CODE ||
                        evs[k].code == BTN_MIDDLE_CODE || evs[k].code == BTN_TOUCH_CODE);
          if (is_btn) {
            drm_commit_abs(d, dev, i);
          }
          drm_handle_evdev_key(d, evs[k].code, evs[k].value);
          if (is_btn && d->debug_log && d->debug_events_left > 0) {
            fprintf(stderr, "[tiven-drm] input dev=%d mouse=(%d,%d) down=%d click=%d\n", i,
                    d->mouse_x, d->mouse_y, d->mouse_down, d->clicked);
            d->debug_events_left--;
          }
        }
      }
    }
    drm_commit_abs(d, dev, i);
  }

  if (d->mouse_x < 0)
    d->mouse_x = 0;
  if (d->mouse_y < 0)
    d->mouse_y = 0;
  if (d->mouse_x >= d->width)
    d->mouse_x = d->width - 1;
  if (d->mouse_y >= d->height)
    d->mouse_y = d->height - 1;

  out->mouse_x = d->mouse_x;
  out->mouse_y = d->mouse_y;
  out->mouse_down = d->mouse_down;
  out->clicked = d->clicked;
  out->right_clicked = d->right_clicked;
  out->scroll_y = d->scroll_y;
  out->width = d->width;
  out->height = d->height;
  out->scale = 1.0f;
  out->should_close = d->should_close;
  d->should_close = 0;
  out->key_pressed = d->key_pressed;
  out->mods = d->mods;
  out->text_len = d->text_len;
  if (d->text_len > 0)
    memcpy(out->text_utf8, d->text_utf8, (size_t)d->text_len);

  d->clicked = 0;
  d->right_clicked = 0;
  d->scroll_y = 0;
  d->key_pressed = 0;
  d->text_len = 0;
}

void drm_backend_wait(DrmBackend *d, int timeout_ms) {
  if (!d || timeout_ms <= 0 || d->input_count <= 0)
    return;
  struct pollfd pfds[DRM_MAX_INPUT_FDS];
  for (int i = 0; i < d->input_count; i++) {
    pfds[i].fd = d->inputs[i].fd;
    pfds[i].events = POLLIN;
    pfds[i].revents = 0;
  }
  int ret;
  do {
    ret = poll(pfds, (nfds_t)d->input_count, timeout_ms);
  } while (ret < 0 && errno == EINTR);
}

void drm_backend_set_vsync(DrmBackend *d, int vsync) {
  if (d)
    d->vsync = vsync ? 1 : 0;
}

void drm_backend_render(DrmBackend *d, const DrawCmd *cmds, int cmd_count, const uint8_t *text_buf,
                        int text_len, UIFrameStats *out_stats) {
  if (!d || !d->cpu)
    return;
  cpu_renderer_render(d->cpu, cmds, cmd_count, text_buf, text_len, out_stats);
  double tp0 = drm_now_ms();

  int is_first = d->first_frame;
  int has_ui_dirty = (!out_stats) || (out_stats->dirty_w > 0 && out_stats->dirty_h > 0);
  int cursor_moved =
      (!d->has_last_cur || d->mouse_x != d->last_cur_x || d->mouse_y != d->last_cur_y);

  if (is_first) {
    DrmRect full = {0, 0, d->width, d->height};
    d->buf_dirty[0] = full;
    d->buf_dirty[1] = full;
  } else {
    if (has_ui_dirty) {
      int ux = out_stats ? out_stats->dirty_x : 0;
      int uy = out_stats ? out_stats->dirty_y : 0;
      int uw = out_stats ? out_stats->dirty_w : d->width;
      int uh = out_stats ? out_stats->dirty_h : d->height;
      drm_rect_union_r(&d->buf_dirty[0], ux, uy, uw, uh);
      drm_rect_union_r(&d->buf_dirty[1], ux, uy, uw, uh);
    }
    if (cursor_moved) {
      if (d->has_last_cur) {
        drm_rect_union_r(&d->buf_dirty[0], d->last_cur_x, d->last_cur_y, 12, 16);
        drm_rect_union_r(&d->buf_dirty[1], d->last_cur_x, d->last_cur_y, 12, 16);
      }
      drm_rect_union_r(&d->buf_dirty[0], d->mouse_x, d->mouse_y, 12, 16);
      drm_rect_union_r(&d->buf_dirty[1], d->mouse_x, d->mouse_y, 12, 16);
    }
  }

  if (!is_first && !has_ui_dirty && !cursor_moved) {
    if (out_stats)
      out_stats->present_ms = 0.0;
    return;
  }

  int stride_px = 0;
  uint32_t *src = cpu_renderer_pixels(d->cpu, &stride_px);
  int back_idx = d->front ^ 1;
  DrmDumbBuf *back = &d->bufs[back_idx];

  DrmRect copy_r = d->buf_dirty[back_idx];
  if (back->has_cursor) {
    drm_rect_union_r(&copy_r, back->cur_x, back->cur_y, 12, 16);
    back->has_cursor = 0;
  }
  if (copy_r.x1 < 0)
    copy_r.x1 = 0;
  if (copy_r.y1 < 0)
    copy_r.y1 = 0;
  if (copy_r.x2 > d->width)
    copy_r.x2 = d->width;
  if (copy_r.y2 > d->height)
    copy_r.y2 = d->height;
  if (copy_r.x2 > copy_r.x1 && copy_r.y2 > copy_r.y1) {
    drm_copy_rect_xrgb(back, src, stride_px, copy_r.x1, copy_r.y1, copy_r.x2 - copy_r.x1,
                       copy_r.y2 - copy_r.y1);
  }

  drm_draw_cursor(back, d->mouse_x, d->mouse_y);
  drm_rect_union_r(&copy_r, d->mouse_x, d->mouse_y, 12, 16);

  if (is_first || !d->vsync || d->page_flip_disabled) {
    d->drmModeSetCrtc(d->fd, d->crtc_id, back->fb_id, 0, 0, &d->conn_id, 1, &d->mode);
    d->front = back_idx;
  } else {
    d->flip_pending = 1;
    int rc = d->drmModePageFlip(d->fd, d->crtc_id, back->fb_id, DRM_MODE_PAGE_FLIP_EVENT,
                                &d->flip_pending);
    if (rc == 0) {
      DrmEventContext evctx = {
          .version = 2, .vblank_handler = NULL, .page_flip_handler = on_drm_page_flip};
      struct pollfd pfd = {.fd = d->fd, .events = POLLIN};
      while (d->flip_pending) {
        int pr;
        do {
          pr = poll(&pfd, 1, 100);
        } while (pr < 0 && errno == EINTR);
        if (pr <= 0)
          break;
        if (pfd.revents & POLLIN)
          d->drmHandleEvent(d->fd, &evctx);
      }
      d->front = back_idx;
    } else {
      int err_code = (rc < 0 && rc != -1) ? -rc : errno;
      d->flip_pending = 0;
      if (err_code == EINVAL || err_code == ENOSYS || err_code == ENOTSUP ||
          err_code == EOPNOTSUPP || err_code == EPERM || err_code == EACCES) {
        d->page_flip_disabled = 1;
      }
      d->drmModeSetCrtc(d->fd, d->crtc_id, back->fb_id, 0, 0, &d->conn_id, 1, &d->mode);
      d->front = back_idx;
    }
  }

  drm_dirty_fb(d, back->fb_id, copy_r.x1, copy_r.y1, copy_r.x2 - copy_r.x1, copy_r.y2 - copy_r.y1);
  d->buf_dirty[back_idx] = (DrmRect){0, 0, 0, 0};
  d->last_cur_x = d->mouse_x;
  d->last_cur_y = d->mouse_y;
  d->has_last_cur = 1;
  d->first_frame = 0;

  if (out_stats)
    out_stats->present_ms = drm_now_ms() - tp0;
}

void drm_backend_close(DrmBackend *d) {
  if (!d)
    return;
  for (int i = 0; i < d->input_count; i++) {
    if (d->inputs[i].fd >= 0)
      close(d->inputs[i].fd);
  }
  if (d->saved_crtc && d->fd >= 0 && d->drmModeSetCrtc) {
    d->drmModeSetCrtc(d->fd, d->saved_crtc->crtc_id, d->saved_crtc->buffer_id, d->saved_crtc->x,
                      d->saved_crtc->y, &d->conn_id, 1, &d->saved_crtc->mode);
    d->drmModeFreeCrtc(d->saved_crtc);
    d->saved_crtc = NULL;
  }
  drm_destroy_dumb_buf(d, &d->bufs[0]);
  drm_destroy_dumb_buf(d, &d->bufs[1]);
  if (d->cpu)
    cpu_renderer_destroy(d->cpu);
  if (d->fd >= 0)
    close(d->fd);
  if (d->drm_lib)
    dlclose(d->drm_lib);
  free(d);
}

const char *drm_backend_detail(DrmBackend *d) { return d ? d->detail : ""; }
int drm_backend_save_ppm(DrmBackend *d, const char *path) {
  return (d && d->cpu) ? cpu_renderer_save_ppm(d->cpu, path) : -1;
}

#endif /* __linux__ && !__ANDROID__ */
