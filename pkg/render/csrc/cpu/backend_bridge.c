#ifndef _WIN32
#define _GNU_SOURCE
#endif
#include "../common/ui_common.h"

#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#ifdef _WIN32
#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#include <windows.h>

typedef struct Win32Backend Win32Backend;
Win32Backend *win32_backend_open(int width, int height, const char *title, int threads,
                                 float scale_override, int decor_mode, int resizable, char *err,
                                 int err_len);
void win32_backend_poll(Win32Backend *w, UIInputState *out);
void win32_backend_wait(Win32Backend *w, int timeout_ms);
void win32_backend_render(Win32Backend *w, const DrawCmd *cmds, int cmd_count,
                          const uint8_t *text_buf, int text_len, UIFrameStats *out_stats);
void win32_backend_close(Win32Backend *w);
const char *win32_backend_detail(Win32Backend *w);
int win32_backend_save_ppm(Win32Backend *w, const char *path);
void win32_window_action(Win32Backend *w, int action);
void win32_window_resize(Win32Backend *w, int edges);
void win32_set_cursor(Win32Backend *w, int cursor_shape);
int win32_clipboard_set(Win32Backend *w, const char *utf8, int len);
int win32_clipboard_get(Win32Backend *w, char *out_buf, int out_cap);
int win32_dnd_take(Win32Backend *w, char *out_buf, int out_cap);
int win32_popup_open(Win32Backend *w, int ax, int ay, int aw, int ah, int pw, int ph);
void win32_popup_close(Win32Backend *w);
int win32_popup_is_open(Win32Backend *w);
void win32_popup_poll(Win32Backend *w, UIInputState *out);
void win32_popup_render(Win32Backend *w, const DrawCmd *cmds, int cmd_count,
                        const uint8_t *text_buf, int text_len);
void win32_set_window_icon(Win32Backend *w, int width, int height, const uint8_t *rgba);
void win32_set_window_title(Win32Backend *w, const char *title);
void win32_set_min_size(Win32Backend *w, int min_w, int min_h);
void win32_set_max_size(Win32Backend *w, int max_w, int max_h);
void win32_set_resizable(Win32Backend *w, int resizable);
#endif

#ifdef __APPLE__
typedef struct CocoaBackend CocoaBackend;
CocoaBackend *cocoa_backend_open(int width, int height, const char *title, int threads,
                                 int resizable, char *err, int err_len);
void cocoa_backend_poll(CocoaBackend *c, UIInputState *out);
void cocoa_backend_wait(CocoaBackend *c, int timeout_ms);
void cocoa_backend_render(CocoaBackend *c, const DrawCmd *cmds, int cmd_count,
                          const uint8_t *text_buf, int text_len, UIFrameStats *out_stats);
void cocoa_backend_close(CocoaBackend *c);
const char *cocoa_backend_detail(CocoaBackend *c);
int cocoa_backend_save_ppm(CocoaBackend *c, const char *path);
void cocoa_set_window_icon(CocoaBackend *c, int width, int height, const uint8_t *rgba);
void cocoa_set_window_title(CocoaBackend *c, const char *title);
void cocoa_set_min_size(CocoaBackend *c, int min_w, int min_h);
void cocoa_set_max_size(CocoaBackend *c, int max_w, int max_h);
void cocoa_set_resizable(CocoaBackend *c, int resizable);
#endif

#if defined(__linux__) && !defined(__ANDROID__)
#include <dirent.h>
#include <unistd.h>

typedef struct WaylandBackend WaylandBackend;
WaylandBackend *wayland_backend_open(int use_egl, int width, int height, const char *title,
                                     int threads, int vsync, float scale_override, int decor_mode,
                                     int resizable, char *err, int err_len);
void wayland_window_action(WaylandBackend *w, int action);
void wayland_window_resize(WaylandBackend *w, int edges);
void wayland_set_cursor(WaylandBackend *w, int cursor_shape);
void wayland_backend_poll(WaylandBackend *w, UIInputState *out);
void wayland_backend_render(WaylandBackend *w, const DrawCmd *cmds, int cmd_count,
                            const uint8_t *text_buf, int text_len, UIFrameStats *out_stats);
void wayland_backend_close(WaylandBackend *w);
const char *wayland_backend_detail(WaylandBackend *w);
int wayland_backend_frame_ready(WaylandBackend *w);
void wayland_backend_wait(WaylandBackend *w, int timeout_ms);
void wayland_backend_set_vsync(WaylandBackend *w, int vsync);
int wayland_backend_save_ppm(WaylandBackend *w, const char *path);
int wayland_clipboard_set(WaylandBackend *w, const char *utf8, int len);
int wayland_clipboard_get(WaylandBackend *w, char *out_buf, int out_cap);
int wayland_dnd_take(WaylandBackend *w, char *out_buf, int out_cap);
int wayland_popup_open(WaylandBackend *w, int ax, int ay, int aw, int ah, int pw, int ph);
void wayland_popup_close(WaylandBackend *w);
int wayland_popup_is_open(WaylandBackend *w);
void wayland_popup_poll(WaylandBackend *w, UIInputState *out);
void wayland_popup_render(WaylandBackend *w, const DrawCmd *cmds, int cmd_count,
                          const uint8_t *text_buf, int text_len);
void wayland_ime_set_active(WaylandBackend *w, int active, int x, int y, int width, int height);
void wayland_set_app_id(WaylandBackend *w, const char *app_id);
void wayland_set_window_icon(WaylandBackend *w, int width, int height, const uint8_t *rgba);
void wayland_set_window_title(WaylandBackend *w, const char *title);
void wayland_set_min_size(WaylandBackend *w, int min_w, int min_h);
void wayland_set_max_size(WaylandBackend *w, int max_w, int max_h);
void wayland_set_resizable(WaylandBackend *w, int resizable);

typedef struct X11Backend X11Backend;
X11Backend *x11_backend_open(int width, int height, const char *title, int threads, int resizable,
                             char *err, int err_len);
void x11_backend_poll(X11Backend *x, UIInputState *out);
void x11_backend_wait(X11Backend *x, int timeout_ms);
void x11_backend_render(X11Backend *x, const DrawCmd *cmds, int cmd_count, const uint8_t *text_buf,
                        int text_len, UIFrameStats *out_stats);
void x11_backend_close(X11Backend *x);
const char *x11_backend_detail(X11Backend *x);
int x11_backend_save_ppm(X11Backend *x, const char *path);
int x11_dnd_take(X11Backend *x, char *out_buf, int out_cap);
void x11_set_window_icon(X11Backend *x, int w, int h, const uint8_t *rgba);
void x11_set_window_title(X11Backend *x, const char *title);
void x11_set_min_size(X11Backend *x, int min_w, int min_h);
void x11_set_max_size(X11Backend *x, int max_w, int max_h);
void x11_set_resizable(X11Backend *x, int resizable);

typedef struct DrmBackend DrmBackend;
DrmBackend *drm_backend_open(int req_w, int req_h, int threads, int vsync, char *err, int err_len);
void drm_backend_poll(DrmBackend *d, UIInputState *out);
void drm_backend_wait(DrmBackend *d, int timeout_ms);
void drm_backend_set_vsync(DrmBackend *d, int vsync);
void drm_backend_render(DrmBackend *d, const DrawCmd *cmds, int cmd_count, const uint8_t *text_buf,
                        int text_len, UIFrameStats *out_stats);
void drm_backend_close(DrmBackend *d);
const char *drm_backend_detail(DrmBackend *d);
int drm_backend_save_ppm(DrmBackend *d, const char *path);

static int probe_hardware_gpu(char *gpu_desc, int desc_len) {
  const char *force_sw = getenv("LIBGL_ALWAYS_SOFTWARE");
  if (force_sw && strcmp(force_sw, "1") == 0) {
    snprintf(gpu_desc, (size_t)desc_len, "LIBGL_ALWAYS_SOFTWARE=1");
    return 0;
  }
  const char *gallium = getenv("GALLIUM_DRIVER");
  if (gallium && (strcmp(gallium, "llvmpipe") == 0 || strcmp(gallium, "softpipe") == 0 ||
                  strcmp(gallium, "swrast") == 0)) {
    snprintf(gpu_desc, (size_t)desc_len, "GALLIUM_DRIVER=%s", gallium);
    return 0;
  }
  if (access("/dev/dri/renderD128", R_OK | W_OK) != 0) {
    snprintf(gpu_desc, (size_t)desc_len, "no /dev/dri/renderD128 (software / headless)");
    return 0;
  }

  DIR *d = opendir("/sys/class/drm");
  if (!d) {
    snprintf(gpu_desc, (size_t)desc_len, "no /sys/class/drm");
    return 0;
  }
  struct dirent *ent;
  int found_hw = 0;
  while ((ent = readdir(d)) != NULL) {
    if (strncmp(ent->d_name, "card", 4) != 0 || strchr(ent->d_name, '-') != NULL)
      continue;
    char path[256];
    snprintf(path, sizeof(path), "/sys/class/drm/%.16s/device/vendor", ent->d_name);
    FILE *f = fopen(path, "r");
    if (!f)
      continue;
    unsigned int vendor = 0;
    if (fscanf(f, "%x", &vendor) == 1) {
      if (vendor == 0x1002) {
        snprintf(gpu_desc, (size_t)desc_len, "AMD GPU (%.16s, PCI 0x1002)", ent->d_name);
        found_hw = 1;
      } else if (vendor == 0x8086) {
        snprintf(gpu_desc, (size_t)desc_len, "Intel GPU (%.16s, PCI 0x8086)", ent->d_name);
        found_hw = 1;
      } else if (vendor == 0x10de) {
        snprintf(gpu_desc, (size_t)desc_len, "NVIDIA GPU (%.16s, PCI 0x10de)", ent->d_name);
        found_hw = 1;
      }
    }
    fclose(f);
    if (found_hw)
      break;
  }
  closedir(d);

  if (!found_hw) {
    snprintf(gpu_desc, (size_t)desc_len, "virtual/software DRM device (avoiding llvmpipe)");
  }
  return found_hw;
}
#elif !defined(_WIN32)
#include <unistd.h>
#endif

const char *ui_detect_optimal_backend(int workload, char *reason_buf, int reason_len) {
  const char *env_bk = getenv("UI_BACKEND");
  if (env_bk && env_bk[0] != '\0') {
    snprintf(reason_buf, (size_t)reason_len, "UI_BACKEND env override");
    return env_bk;
  }

#ifdef _WIN32
  (void)workload;
  snprintf(reason_buf, (size_t)reason_len, "Windows native Win32 GDI Dirty-DIB");
  return "win32-gdi";
#elif defined(__APPLE__)
  (void)workload;
  snprintf(reason_buf, (size_t)reason_len, "macOS native Cocoa CGImage");
  return "cocoa";
#elif defined(__linux__) && !defined(__ANDROID__)
  const char *wl_dpy = getenv("WAYLAND_DISPLAY");
  const char *x11_dpy = getenv("DISPLAY");
  int has_wl = (wl_dpy && wl_dpy[0] != '\0');
  int has_x11 = (x11_dpy && x11_dpy[0] != '\0');

  if (!has_wl && !has_x11) {
    snprintf(reason_buf, (size_t)reason_len, "no WAYLAND_DISPLAY or DISPLAY");
    return "headless";
  }
  if (!has_wl && has_x11) {
    snprintf(reason_buf, (size_t)reason_len, "X11 session (DISPLAY=%s)", x11_dpy);
    return "x11-shm";
  }

  char gpu_desc[128] = {0};
  int has_hw_gpu = probe_hardware_gpu(gpu_desc, (int)sizeof(gpu_desc));

  if (workload == 0) {
    snprintf(reason_buf, (size_t)reason_len, "light/standard UI -> instant CPU wl_shm (HW GPU: %s)",
             has_hw_gpu ? gpu_desc : "none/sw");
    return "wayland-shm";
  }
  if (has_hw_gpu) {
    snprintf(reason_buf, (size_t)reason_len, "heavy/GPU profile + %s -> Wayland EGL SDF", gpu_desc);
    return "wayland-egl";
  }
  snprintf(reason_buf, (size_t)reason_len, "heavy profile but %s -> fallback CPU wl_shm", gpu_desc);
  return "wayland-shm";
#else
  (void)workload;
  snprintf(reason_buf, (size_t)reason_len, "fallback headless");
  return "headless";
#endif
}

enum BackendKind {
  BK_HEADLESS = 0,
  BK_WAYLAND_SHM,
  BK_WAYLAND_EGL,
  BK_WAYLAND_VK,
  BK_X11_SHM,
  BK_DRM,
  BK_WIN32_GDI,
  BK_COCOA
};

struct UIBackend {
  enum BackendKind kind;
  int width, height;
  float scale;
  int decor_mode;
  char detail[160];
  char *fallback_clip;
  int fallback_clip_len;
  union {
    CpuRenderer *headless;
#if defined(__linux__) && !defined(__ANDROID__)
    WaylandBackend *wl;
    X11Backend *x11;
    DrmBackend *drm;
#endif
#ifdef _WIN32
    Win32Backend *win32;
#endif
#ifdef __APPLE__
    CocoaBackend *cocoa;
#endif
  } impl;
};

UIBackend *ui_open(const char *backend_name, int width, int height, const char *title, int threads,
                   int vsync, float scale_override, int decor_mode, int resizable, char *err_buf,
                   int err_buf_len) {
  (void)title;
  (void)vsync;
  (void)resizable;
  UIBackend *b = (UIBackend *)calloc(1, sizeof(UIBackend));
  if (!b)
    return NULL;
  b->width = width;
  b->height = height;
  b->scale = scale_override > 0.1f ? scale_override : 1.0f;
  b->decor_mode = decor_mode;

#if defined(__linux__) && !defined(__ANDROID__)
  if (strcmp(backend_name, "wayland-shm") == 0) {
    b->kind = BK_WAYLAND_SHM;
    b->impl.wl = wayland_backend_open(0, width, height, title, threads, vsync, scale_override,
                                      decor_mode, resizable, err_buf, err_buf_len);
    if (!b->impl.wl) {
      free(b);
      return NULL;
    }
    snprintf(b->detail, sizeof(b->detail), "%s", wayland_backend_detail(b->impl.wl));
    return b;
  } else if (strcmp(backend_name, "wayland-egl") == 0) {
    b->kind = BK_WAYLAND_EGL;
    b->impl.wl = wayland_backend_open(1, width, height, title, threads, vsync, scale_override,
                                      decor_mode, resizable, err_buf, err_buf_len);
    if (!b->impl.wl) {
      free(b);
      return NULL;
    }
    snprintf(b->detail, sizeof(b->detail), "%s", wayland_backend_detail(b->impl.wl));
    return b;
  } else if (strcmp(backend_name, "wayland-vk") == 0) {
    b->kind = BK_WAYLAND_VK;
    b->impl.wl = wayland_backend_open(2, width, height, title, threads, vsync, scale_override,
                                      decor_mode, resizable, err_buf, err_buf_len);
    if (!b->impl.wl) {
      free(b);
      return NULL;
    }
    snprintf(b->detail, sizeof(b->detail), "%s", wayland_backend_detail(b->impl.wl));
    return b;
  } else if (strcmp(backend_name, "x11-shm") == 0) {
    b->kind = BK_X11_SHM;
    b->impl.x11 = x11_backend_open(width, height, title, threads, resizable, err_buf, err_buf_len);
    if (!b->impl.x11) {
      free(b);
      return NULL;
    }
    snprintf(b->detail, sizeof(b->detail), "%s", x11_backend_detail(b->impl.x11));
    return b;
  } else if (strcmp(backend_name, "drm") == 0 || strcmp(backend_name, "drm-kms") == 0) {
    b->kind = BK_DRM;
    b->impl.drm = drm_backend_open(width, height, threads, vsync, err_buf, err_buf_len);
    if (!b->impl.drm) {
      free(b);
      return NULL;
    }
    snprintf(b->detail, sizeof(b->detail), "%s", drm_backend_detail(b->impl.drm));
    return b;
  }
#endif

#ifdef _WIN32
  if (strcmp(backend_name, "win32-gdi") == 0 || strcmp(backend_name, "win32") == 0) {
    b->kind = BK_WIN32_GDI;
    b->impl.win32 = win32_backend_open(width, height, title, threads, scale_override, decor_mode,
                                       resizable, err_buf, err_buf_len);
    if (!b->impl.win32) {
      free(b);
      return NULL;
    }
    snprintf(b->detail, sizeof(b->detail), "%s", win32_backend_detail(b->impl.win32));
    return b;
  }
#endif

#ifdef __APPLE__
  if (strcmp(backend_name, "cocoa") == 0 || strcmp(backend_name, "macos") == 0) {
    b->kind = BK_COCOA;
    b->impl.cocoa =
        cocoa_backend_open(width, height, title, threads, resizable, err_buf, err_buf_len);
    if (!b->impl.cocoa) {
      free(b);
      return NULL;
    }
    snprintf(b->detail, sizeof(b->detail), "%s", cocoa_backend_detail(b->impl.cocoa));
    return b;
  }
#endif

  if (strcmp(backend_name, "headless") == 0) {
    b->kind = BK_HEADLESS;
    int pw = (int)roundf((float)width * b->scale);
    int ph = (int)roundf((float)height * b->scale);
    b->impl.headless = cpu_renderer_create(pw, ph, threads);
    if (!b->impl.headless) {
      snprintf(err_buf, (size_t)err_buf_len, "failed to allocate headless CPU renderer");
      free(b);
      return NULL;
    }
    snprintf(b->detail, sizeof(b->detail), "Headless CPU (64x32 tiles, %dT SIMD)", threads);
    return b;
  }

  snprintf(err_buf, (size_t)err_buf_len, "unknown or unavailable backend '%s'", backend_name);
  free(b);
  return NULL;
}

void ui_close(UIBackend *b) {
  if (!b)
    return;
  free(b->fallback_clip);
  switch (b->kind) {
  case BK_HEADLESS:
    cpu_renderer_destroy(b->impl.headless);
    break;
#if defined(__linux__) && !defined(__ANDROID__)
  case BK_WAYLAND_SHM:
  case BK_WAYLAND_EGL:
  case BK_WAYLAND_VK:
    wayland_backend_close(b->impl.wl);
    break;
  case BK_X11_SHM:
    x11_backend_close(b->impl.x11);
    break;
  case BK_DRM:
    drm_backend_close(b->impl.drm);
    break;
#endif
#ifdef _WIN32
  case BK_WIN32_GDI:
    win32_backend_close(b->impl.win32);
    break;
#endif
#ifdef __APPLE__
  case BK_COCOA:
    cocoa_backend_close(b->impl.cocoa);
    break;
#endif
  default:
    break;
  }
  free(b);
}

void ui_poll(UIBackend *b, UIInputState *out_input) {
  memset(out_input, 0, sizeof(*out_input));
  out_input->width = b->width;
  out_input->height = b->height;
  out_input->scale = b->scale;
  switch (b->kind) {
  case BK_HEADLESS:
    out_input->is_csd = (b->decor_mode == UI_DECOR_CSD) ? 1 : 0;
    break;
#if defined(__linux__) && !defined(__ANDROID__)
  case BK_WAYLAND_SHM:
  case BK_WAYLAND_EGL:
  case BK_WAYLAND_VK:
    wayland_backend_poll(b->impl.wl, out_input);
    break;
  case BK_X11_SHM:
    x11_backend_poll(b->impl.x11, out_input);
    break;
  case BK_DRM:
    drm_backend_poll(b->impl.drm, out_input);
    break;
#endif
#ifdef _WIN32
  case BK_WIN32_GDI:
    win32_backend_poll(b->impl.win32, out_input);
    break;
#endif
#ifdef __APPLE__
  case BK_COCOA:
    cocoa_backend_poll(b->impl.cocoa, out_input);
    break;
#endif
  default:
    break;
  }
  b->width = out_input->width;
  b->height = out_input->height;
  if (out_input->scale > 0.1f)
    b->scale = out_input->scale;
}

void ui_render(UIBackend *b, const DrawCmd *cmds, int cmd_count, const uint8_t *text_buf,
               int text_len, UIFrameStats *out_stats) {
  memset(out_stats, 0, sizeof(*out_stats));
  switch (b->kind) {
  case BK_HEADLESS:
    cpu_renderer_render(b->impl.headless, cmds, cmd_count, text_buf, text_len, out_stats);
    break;
#if defined(__linux__) && !defined(__ANDROID__)
  case BK_WAYLAND_SHM:
  case BK_WAYLAND_EGL:
  case BK_WAYLAND_VK:
    wayland_backend_render(b->impl.wl, cmds, cmd_count, text_buf, text_len, out_stats);
    break;
  case BK_X11_SHM:
    x11_backend_render(b->impl.x11, cmds, cmd_count, text_buf, text_len, out_stats);
    break;
  case BK_DRM:
    drm_backend_render(b->impl.drm, cmds, cmd_count, text_buf, text_len, out_stats);
    break;
#endif
#ifdef _WIN32
  case BK_WIN32_GDI:
    win32_backend_render(b->impl.win32, cmds, cmd_count, text_buf, text_len, out_stats);
    break;
#endif
#ifdef __APPLE__
  case BK_COCOA:
    cocoa_backend_render(b->impl.cocoa, cmds, cmd_count, text_buf, text_len, out_stats);
    break;
#endif
  default:
    break;
  }
}

const char *ui_backend_detail(UIBackend *b) {
  if (!b)
    return "";
  return b->detail;
}

int ui_save_screenshot_ppm(UIBackend *b, const char *path) {
  if (!b)
    return -1;
  switch (b->kind) {
  case BK_HEADLESS:
    return cpu_renderer_save_ppm(b->impl.headless, path);
#if defined(__linux__) && !defined(__ANDROID__)
  case BK_WAYLAND_SHM:
    return wayland_backend_save_ppm(b->impl.wl, path);
  case BK_X11_SHM:
    return x11_backend_save_ppm(b->impl.x11, path);
  case BK_DRM:
    return drm_backend_save_ppm(b->impl.drm, path);
#endif
#ifdef _WIN32
  case BK_WIN32_GDI:
    return win32_backend_save_ppm(b->impl.win32, path);
#endif
#ifdef __APPLE__
  case BK_COCOA:
    return cocoa_backend_save_ppm(b->impl.cocoa, path);
#endif
  default:
    return -1;
  }
}

int ui_frame_ready(UIBackend *b) {
  if (!b)
    return 1;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    return wayland_backend_frame_ready(b->impl.wl);
  }
#endif
  return 1;
}

void ui_set_vsync(UIBackend *b, int vsync) {
  (void)vsync;
  if (!b)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_backend_set_vsync(b->impl.wl, vsync);
  } else if (b->kind == BK_DRM) {
    drm_backend_set_vsync(b->impl.drm, vsync);
  }
#endif
}

void ui_wait_events(UIBackend *b, int timeout_ms) {
  if (!b)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_backend_wait(b->impl.wl, timeout_ms);
    return;
  } else if (b->kind == BK_X11_SHM) {
    x11_backend_wait(b->impl.x11, timeout_ms);
    return;
  } else if (b->kind == BK_DRM) {
    drm_backend_wait(b->impl.drm, timeout_ms);
    return;
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_backend_wait(b->impl.win32, timeout_ms);
    return;
  }
  if (timeout_ms > 0)
    Sleep((DWORD)timeout_ms);
#elif defined(__APPLE__)
  if (b->kind == BK_COCOA) {
    cocoa_backend_wait(b->impl.cocoa, timeout_ms);
    return;
  }
  if (timeout_ms > 0)
    usleep((useconds_t)timeout_ms * 1000u);
#else
  if (timeout_ms > 0)
    usleep((useconds_t)timeout_ms * 1000u);
#endif
}

int ui_clipboard_set(UIBackend *b, const char *utf8, int len) {
  if (!b || !utf8 || len <= 0)
    return -1;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    return wayland_clipboard_set(b->impl.wl, utf8, len);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    return win32_clipboard_set(b->impl.win32, utf8, len);
  }
#endif
  free(b->fallback_clip);
  b->fallback_clip = (char *)malloc((size_t)len + 1);
  if (!b->fallback_clip)
    return -1;
  memcpy(b->fallback_clip, utf8, (size_t)len);
  b->fallback_clip[len] = '\0';
  b->fallback_clip_len = len;
  return 0;
}

int ui_clipboard_get(UIBackend *b, char *out_buf, int out_cap) {
  if (!b || !out_buf || out_cap <= 1)
    return 0;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    return wayland_clipboard_get(b->impl.wl, out_buf, out_cap);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    return win32_clipboard_get(b->impl.win32, out_buf, out_cap);
  }
#endif
  if (b->fallback_clip && b->fallback_clip_len > 0) {
    int n = b->fallback_clip_len < (out_cap - 1) ? b->fallback_clip_len : (out_cap - 1);
    memcpy(out_buf, b->fallback_clip, (size_t)n);
    out_buf[n] = '\0';
    return n;
  }
  return 0;
}

void ui_window_action(UIBackend *b, int action) {
  (void)action;
  if (!b)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_window_action(b->impl.wl, action);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_window_action(b->impl.win32, action);
  }
#endif
}

void ui_window_resize(UIBackend *b, int edges) {
  (void)edges;
  if (!b)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_window_resize(b->impl.wl, edges);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_window_resize(b->impl.win32, edges);
  }
#endif
}

void ui_set_cursor(UIBackend *b, int cursor_shape) {
  (void)cursor_shape;
  if (!b)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_set_cursor(b->impl.wl, cursor_shape);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_set_cursor(b->impl.win32, cursor_shape);
  }
#endif
}

int ui_dnd_take(UIBackend *b, char *out_buf, int out_cap) {
  if (!b || !out_buf || out_cap <= 1)
    return 0;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    return wayland_dnd_take(b->impl.wl, out_buf, out_cap);
  } else if (b->kind == BK_X11_SHM) {
    return x11_dnd_take(b->impl.x11, out_buf, out_cap);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    return win32_dnd_take(b->impl.win32, out_buf, out_cap);
  }
#endif
  return 0;
}

int ui_popup_open(UIBackend *b, int anchor_x, int anchor_y, int anchor_w, int anchor_h, int popup_w,
                  int popup_h) {
  (void)anchor_x;
  (void)anchor_y;
  (void)anchor_w;
  (void)anchor_h;
  (void)popup_w;
  (void)popup_h;
  if (!b)
    return 0;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    return wayland_popup_open(b->impl.wl, anchor_x, anchor_y, anchor_w, anchor_h, popup_w, popup_h);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    return win32_popup_open(b->impl.win32, anchor_x, anchor_y, anchor_w, anchor_h, popup_w,
                            popup_h);
  }
#endif
  return 0;
}

void ui_popup_close(UIBackend *b) {
  if (!b)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_popup_close(b->impl.wl);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_popup_close(b->impl.win32);
  }
#endif
}

int ui_popup_is_open(UIBackend *b) {
  if (!b)
    return 0;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    return wayland_popup_is_open(b->impl.wl);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    return win32_popup_is_open(b->impl.win32);
  }
#endif
  return 0;
}

void ui_popup_poll(UIBackend *b, UIInputState *out_input) {
  if (!b || !out_input)
    return;
  memset(out_input, 0, sizeof(*out_input));
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_popup_poll(b->impl.wl, out_input);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_popup_poll(b->impl.win32, out_input);
  }
#endif
}

void ui_popup_render(UIBackend *b, const DrawCmd *cmds, int cmd_count, const uint8_t *text_buf,
                     int text_len) {
  (void)cmds;
  (void)cmd_count;
  (void)text_buf;
  (void)text_len;
  if (!b)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_popup_render(b->impl.wl, cmds, cmd_count, text_buf, text_len);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_popup_render(b->impl.win32, cmds, cmd_count, text_buf, text_len);
  }
#endif
}

void ui_ime_set_active(UIBackend *b, int active, int x, int y, int w, int h) {
  (void)active;
  (void)x;
  (void)y;
  (void)w;
  (void)h;
  if (!b)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_ime_set_active(b->impl.wl, active, x, y, w, h);
  }
#endif
}

void ui_set_app_id(UIBackend *b, const char *app_id) {
  (void)app_id;
  if (!b || !app_id || !app_id[0])
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_set_app_id(b->impl.wl, app_id);
  }
#endif
}

void ui_set_window_icon(UIBackend *b, int w, int h, const uint8_t *rgba) {
  (void)w;
  (void)h;
  (void)rgba;
  if (!b || !rgba || w <= 0 || h <= 0)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_set_window_icon(b->impl.wl, w, h, rgba);
  } else if (b->kind == BK_X11_SHM) {
    x11_set_window_icon(b->impl.x11, w, h, rgba);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_set_window_icon(b->impl.win32, w, h, rgba);
  }
#endif
#ifdef __APPLE__
  if (b->kind == BK_COCOA) {
    cocoa_set_window_icon(b->impl.cocoa, w, h, rgba);
  }
#endif
}

void ui_set_min_size(UIBackend *b, int min_w, int min_h) {
  (void)min_w;
  (void)min_h;
  if (!b)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_set_min_size(b->impl.wl, min_w, min_h);
  } else if (b->kind == BK_X11_SHM) {
    x11_set_min_size(b->impl.x11, min_w, min_h);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_set_min_size(b->impl.win32, min_w, min_h);
  }
#endif
#ifdef __APPLE__
  if (b->kind == BK_COCOA) {
    cocoa_set_min_size(b->impl.cocoa, min_w, min_h);
  }
#endif
}

void ui_set_max_size(UIBackend *b, int max_w, int max_h) {
  (void)max_w;
  (void)max_h;
  if (!b)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_set_max_size(b->impl.wl, max_w, max_h);
  } else if (b->kind == BK_X11_SHM) {
    x11_set_max_size(b->impl.x11, max_w, max_h);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_set_max_size(b->impl.win32, max_w, max_h);
  }
#endif
#ifdef __APPLE__
  if (b->kind == BK_COCOA) {
    cocoa_set_max_size(b->impl.cocoa, max_w, max_h);
  }
#endif
}

void ui_set_resizable(UIBackend *b, int resizable) {
  (void)resizable;
  if (!b)
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_set_resizable(b->impl.wl, resizable);
  } else if (b->kind == BK_X11_SHM) {
    x11_set_resizable(b->impl.x11, resizable);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_set_resizable(b->impl.win32, resizable);
  }
#endif
#ifdef __APPLE__
  if (b->kind == BK_COCOA) {
    cocoa_set_resizable(b->impl.cocoa, resizable);
  }
#endif
}

void ui_set_window_title(UIBackend *b, const char *title) {
  (void)title;
  if (!b || !title || !title[0])
    return;
#if defined(__linux__) && !defined(__ANDROID__)
  if (b->kind == BK_WAYLAND_SHM || b->kind == BK_WAYLAND_EGL || b->kind == BK_WAYLAND_VK) {
    wayland_set_window_title(b->impl.wl, title);
  } else if (b->kind == BK_X11_SHM) {
    x11_set_window_title(b->impl.x11, title);
  }
#endif
#ifdef _WIN32
  if (b->kind == BK_WIN32_GDI) {
    win32_set_window_title(b->impl.win32, title);
  }
#endif
#ifdef __APPLE__
  if (b->kind == BK_COCOA) {
    cocoa_set_window_title(b->impl.cocoa, title);
  }
#endif
}
