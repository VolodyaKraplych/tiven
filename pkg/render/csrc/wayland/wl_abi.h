#ifndef TIVEN_WL_ABI_H
#define TIVEN_WL_ABI_H

#include "../common/ui_helpers.h"

#include "../common/ui_common.h"
#include "wl_state.h"
#include "../vulkan/backend_vulkan.h"
#include "../cpu/font_engine.h"
#include "../cpu/texture_cache.h"
#include "../cpu/font8x8.h"

#include <dlfcn.h>
#include <errno.h>
#include <fcntl.h>
#include <poll.h>
#include <math.h>
#include <signal.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/syscall.h>
#include <time.h>
#include <unistd.h>

#define wl_now_ms ui_now_ms

/* Minimal ABI-exact Wayland core, xdg-shell, fractional scale, and viewporter types (via dlopen) */
struct wl_proxy;
struct wl_display;
struct wl_array {
  size_t size;
  size_t alloc;
  void *data;
};
struct wl_message {
  const char *name;
  const char *signature;
  const struct wl_interface **types;
};
struct wl_interface {
  const char *name;
  int version;
  int method_count;
  const struct wl_message *methods;
  int event_count;
  const struct wl_message *events;
};

#define WL_MARSHAL_FLAG_DESTROY (1u << 0)
#define WL_SHM_FORMAT_XRGB8888 1u
#define WL_SEAT_CAP_POINTER 1u
#define WL_SEAT_CAP_KEYBOARD 2u

typedef struct wl_display *(*pfn_wl_display_connect)(const char *);
typedef void (*pfn_wl_display_disconnect)(struct wl_display *);
typedef int (*pfn_wl_display_dispatch)(struct wl_display *);
typedef int (*pfn_wl_display_dispatch_pending)(struct wl_display *);
typedef int (*pfn_wl_display_prepare_read)(struct wl_display *);
typedef int (*pfn_wl_display_read_events)(struct wl_display *);
typedef void (*pfn_wl_display_cancel_read)(struct wl_display *);
typedef int (*pfn_wl_display_roundtrip)(struct wl_display *);
typedef int (*pfn_wl_display_flush)(struct wl_display *);
typedef int (*pfn_wl_display_get_fd)(struct wl_display *);
typedef int (*pfn_wl_proxy_add_listener)(struct wl_proxy *, void (**)(void), void *);
typedef void (*pfn_wl_proxy_destroy)(struct wl_proxy *);
typedef uint32_t (*pfn_wl_proxy_get_version)(struct wl_proxy *);
typedef struct wl_proxy *(*pfn_wl_proxy_marshal_flags)(struct wl_proxy *, uint32_t,
                                                       const struct wl_interface *, uint32_t,
                                                       uint32_t, ...);

static const struct wl_interface xdg_wm_base_iface;
static const struct wl_interface xdg_surface_iface;
static const struct wl_interface xdg_toplevel_iface;
static const struct wl_interface xdg_positioner_iface;
static const struct wl_interface xdg_popup_iface;
static const struct wl_interface wp_fractional_scale_mgr_iface;
static const struct wl_interface wp_fractional_scale_iface;
static const struct wl_interface wp_viewporter_iface;
static const struct wl_interface wp_viewport_iface;

static const struct wl_interface *wl_null_types[] = {NULL, NULL, NULL, NULL};
static const struct wl_interface *xdg_get_surf_types[] = {&xdg_surface_iface, NULL};
static const struct wl_interface *xdg_get_top_types[] = {&xdg_toplevel_iface};
static const struct wl_interface *xdg_create_pos_types[] = {&xdg_positioner_iface};
static const struct wl_interface *xdg_get_popup_types[] = {&xdg_popup_iface, &xdg_surface_iface,
                                                           &xdg_positioner_iface};
static const struct wl_interface *frac_get_types[] = {&wp_fractional_scale_iface, NULL};
static const struct wl_interface *vp_get_types[] = {&wp_viewport_iface, NULL};

static const struct wl_message xdg_wm_base_reqs[] = {
    {"destroy", "", wl_null_types},
    {"create_positioner", "n", xdg_create_pos_types},
    {"get_xdg_surface", "no", xdg_get_surf_types},
    {"pong", "u", wl_null_types},
};
static const struct wl_message xdg_wm_base_evts[] = {
    {"ping", "u", wl_null_types},
};
static const struct wl_interface xdg_wm_base_iface = {"xdg_wm_base",    1, 4,
                                                      xdg_wm_base_reqs, 1, xdg_wm_base_evts};

static const struct wl_message xdg_surface_reqs[] = {
    {"destroy", "", wl_null_types},
    {"get_toplevel", "n", xdg_get_top_types},
    {"get_popup", "n?oo", xdg_get_popup_types},
    {"set_window_geometry", "iiii", wl_null_types},
    {"ack_configure", "u", wl_null_types},
};
static const struct wl_message xdg_surface_evts[] = {
    {"configure", "u", wl_null_types},
};
static const struct wl_interface xdg_surface_iface = {"xdg_surface",    1, 5,
                                                      xdg_surface_reqs, 1, xdg_surface_evts};

static const struct wl_message xdg_toplevel_reqs[] = {
    {"destroy", "", wl_null_types},
    {"set_parent", "?o", wl_null_types},
    {"set_title", "s", wl_null_types},
    {"set_app_id", "s", wl_null_types},
    {"show_window_menu", "ouii", wl_null_types},
    {"move", "ou", wl_null_types},
    {"resize", "ouu", wl_null_types},
    {"set_max_size", "ii", wl_null_types},
    {"set_min_size", "ii", wl_null_types},
    {"set_maximized", "", wl_null_types},
    {"unset_maximized", "", wl_null_types},
    {"set_fullscreen", "?o", wl_null_types},
    {"unset_fullscreen", "", wl_null_types},
    {"set_minimized", "", wl_null_types},
};
static const struct wl_message xdg_toplevel_evts[] = {
    {"configure", "iia", wl_null_types},
    {"close", "", wl_null_types},
};
static const struct wl_interface xdg_toplevel_iface = {"xdg_toplevel",    1, 14,
                                                       xdg_toplevel_reqs, 2, xdg_toplevel_evts};

static const struct wl_message xdg_positioner_reqs[] = {
    {"destroy", "", wl_null_types},
    {"set_size", "ii", wl_null_types},
    {"set_anchor_rect", "iiii", wl_null_types},
    {"set_anchor", "u", wl_null_types},
    {"set_gravity", "u", wl_null_types},
    {"set_constraint_adjustment", "u", wl_null_types},
    {"set_offset", "ii", wl_null_types},
};
static const struct wl_interface xdg_positioner_iface = {"xdg_positioner",    1, 7,
                                                         xdg_positioner_reqs, 0, NULL};

static const struct wl_message xdg_popup_reqs[] = {
    {"destroy", "", wl_null_types},
    {"grab", "ou", wl_null_types},
};
static const struct wl_message xdg_popup_evts[] = {
    {"configure", "iiii", wl_null_types},
    {"popup_done", "", wl_null_types},
};
static const struct wl_interface xdg_popup_iface = {"xdg_popup",    1, 2,
                                                    xdg_popup_reqs, 2, xdg_popup_evts};

/* wp_fractional_scale_v1 */
static const struct wl_message wp_frac_mgr_reqs[] = {
    {"destroy", "", wl_null_types},
    {"get_fractional_scale", "no", frac_get_types},
};
static const struct wl_interface wp_fractional_scale_mgr_iface = {
    "wp_fractional_scale_manager_v1", 1, 2, wp_frac_mgr_reqs, 0, NULL};
static const struct wl_message wp_frac_reqs[] = {
    {"destroy", "", wl_null_types},
};
static const struct wl_message wp_frac_evts[] = {
    {"preferred_scale", "u", wl_null_types},
};
static const struct wl_interface wp_fractional_scale_iface = {
    "wp_fractional_scale_v1", 1, 1, wp_frac_reqs, 1, wp_frac_evts};

/* wp_viewporter */
static const struct wl_message wp_vp_mgr_reqs[] = {
    {"destroy", "", wl_null_types},
    {"get_viewport", "no", vp_get_types},
};
static const struct wl_interface wp_viewporter_iface = {"wp_viewporter", 1, 2,
                                                        wp_vp_mgr_reqs,  0, NULL};
static const struct wl_message wp_vp_reqs[] = {
    {"destroy", "", wl_null_types},
    {"set_source", "ffff", wl_null_types},
    {"set_destination", "ii", wl_null_types},
};
static const struct wl_interface wp_viewport_iface = {"wp_viewport", 1, 3, wp_vp_reqs, 0, NULL};

/* zwp_text_input_v3 (Wayland IME for CJK / dead keys / system input methods) */
static const struct wl_interface zwp_text_input_v3_iface;
static const struct wl_interface *zwp_ti_get_types[] = {&zwp_text_input_v3_iface, NULL};
static const struct wl_message zwp_ti_mgr_reqs[] = {
    {"destroy", "", wl_null_types},
    {"get_text_input", "no", zwp_ti_get_types},
};
static const struct wl_interface zwp_text_input_mgr_v3_iface = {
    "zwp_text_input_manager_v3", 1, 2, zwp_ti_mgr_reqs, 0, NULL};
static const struct wl_message zwp_ti_reqs[] = {
    {"destroy", "", wl_null_types},
    {"enable", "", wl_null_types},
    {"disable", "", wl_null_types},
    {"set_surrounding_text", "sii", wl_null_types},
    {"set_text_change_cause", "u", wl_null_types},
    {"set_content_type", "uu", wl_null_types},
    {"set_cursor_rectangle", "iiii", wl_null_types},
    {"commit", "", wl_null_types},
};
static const struct wl_message zwp_ti_evts[] = {
    {"enter", "o", wl_null_types},
    {"leave", "o", wl_null_types},
    {"preedit_string", "?sii", wl_null_types},
    {"commit_string", "?s", wl_null_types},
    {"delete_surrounding_text", "uu", wl_null_types},
    {"done", "u", wl_null_types},
};
static const struct wl_interface zwp_text_input_v3_iface = {"zwp_text_input_v3", 1, 8,
                                                            zwp_ti_reqs,         6, zwp_ti_evts};

/* zxdg_decoration_manager_v1 & zxdg_toplevel_decoration_v1 */
static const struct wl_interface zxdg_toplevel_decor_iface;
static const struct wl_interface *decor_get_types[] = {&zxdg_toplevel_decor_iface,
                                                       &xdg_toplevel_iface};
static const struct wl_message zxdg_decor_mgr_reqs[] = {
    {"destroy", "", wl_null_types},
    {"get_toplevel_decoration", "no", decor_get_types},
};
static const struct wl_interface zxdg_decor_mgr_iface = {"zxdg_decoration_manager_v1", 1, 2,
                                                         zxdg_decor_mgr_reqs,          0, NULL};
static const struct wl_message zxdg_toplevel_decor_reqs[] = {
    {"destroy", "", wl_null_types},
    {"set_mode", "u", wl_null_types},
    {"unset_mode", "", wl_null_types},
};
static const struct wl_message zxdg_toplevel_decor_evts[] = {
    {"configure", "u", wl_null_types},
};
static const struct wl_interface zxdg_toplevel_decor_iface = {
    "zxdg_toplevel_decoration_v1", 1, 3, zxdg_toplevel_decor_reqs, 1, zxdg_toplevel_decor_evts};

/* xdg_toplevel_icon_manager_v1 & xdg_toplevel_icon_v1 */
static const struct wl_interface xdg_toplevel_icon_iface;
static const struct wl_interface *icon_create_types[] = {&xdg_toplevel_icon_iface};
static const struct wl_interface *icon_set_types[] = {&xdg_toplevel_iface,
                                                      &xdg_toplevel_icon_iface};
static const struct wl_interface *icon_add_buf_types[] = {NULL, NULL};
static const struct wl_message xdg_icon_mgr_reqs[] = {
    {"destroy", "", wl_null_types},
    {"create_icon", "n", icon_create_types},
    {"set_icon", "o?o", icon_set_types},
};
static const struct wl_message xdg_icon_mgr_evts[] = {
    {"icon_size", "i", wl_null_types},
    {"done", "", wl_null_types},
};
static const struct wl_interface xdg_icon_mgr_iface = {
    "xdg_toplevel_icon_manager_v1", 1, 3, xdg_icon_mgr_reqs, 2, xdg_icon_mgr_evts};
static const struct wl_message xdg_toplevel_icon_reqs[] = {
    {"destroy", "", wl_null_types},
    {"set_name", "s", wl_null_types},
    {"add_buffer", "oi", icon_add_buf_types},
};
static const struct wl_interface xdg_toplevel_icon_iface = {"xdg_toplevel_icon_v1", 1, 3,
                                                            xdg_toplevel_icon_reqs, 0, NULL};

/* wp_cursor_shape_manager_v1 & wp_cursor_shape_device_v1 */
static const struct wl_interface wp_cursor_shape_dev_iface;
static const struct wl_interface *cursor_get_ptr_types[] = {&wp_cursor_shape_dev_iface, NULL};
static const struct wl_message wp_cursor_mgr_reqs[] = {
    {"destroy", "", wl_null_types},
    {"get_pointer", "no", cursor_get_ptr_types},
    {"get_tablet_tool_v2", "no", wl_null_types},
};
static const struct wl_interface wp_cursor_shape_mgr_iface = {
    "wp_cursor_shape_manager_v1", 1, 3, wp_cursor_mgr_reqs, 0, NULL};
static const struct wl_message wp_cursor_dev_reqs[] = {
    {"destroy", "", wl_null_types},
    {"set_shape", "uu", wl_null_types},
};
static const struct wl_interface wp_cursor_shape_dev_iface = {"wp_cursor_shape_device_v1", 1, 2,
                                                              wp_cursor_dev_reqs,          0, NULL};

/* EGL and GLES 3.0 typedefs */
typedef void *EGLDisplay;
typedef void *EGLConfig;
typedef void *EGLContext;
typedef void *EGLSurface;
typedef int32_t EGLint;
typedef uint32_t EGLBoolean;
typedef uint32_t EGLenum;
typedef uint32_t GLuint;
typedef int32_t GLint;
typedef int32_t GLsizei;
typedef uint32_t GLenum;
typedef uint8_t GLboolean;
typedef float GLfloat;
typedef ptrdiff_t GLsizeiptr;

#define EGL_SURFACE_TYPE 0x3033
#define EGL_WINDOW_BIT 0x0004
#define EGL_RED_SIZE 0x3024
#define EGL_GREEN_SIZE 0x3023
#define EGL_BLUE_SIZE 0x3022
#define EGL_ALPHA_SIZE 0x3021
#define EGL_RENDERABLE_TYPE 0x3040
#define EGL_OPENGL_ES3_BIT 0x0040
#define EGL_NONE 0x3038
#define EGL_OPENGL_ES_API 0x30A0
#define EGL_CONTEXT_MAJOR_VERSION 0x3098
#define EGL_CONTEXT_MINOR_VERSION 0x30FB
#define EGL_DEPTH_SIZE 0x3025
#define EGL_STENCIL_SIZE 0x3026
#define EGL_EXTENSIONS 0x3055
#define EGL_BUFFER_AGE_EXT 0x313D
#define GL_SCISSOR_TEST 0x0C11

#define GL_VERTEX_SHADER 0x8B31
#define GL_FRAGMENT_SHADER 0x8B30
#define GL_COMPILE_STATUS 0x8B81
#define GL_LINK_STATUS 0x8B82
#define GL_ARRAY_BUFFER 0x8892
#define GL_DYNAMIC_DRAW 0x88E8
#define GL_FLOAT 0x1406
#define GL_UNSIGNED_BYTE 0x1401
#define GL_TRIANGLE_STRIP 0x0005
#define GL_BLEND 0x0BE2
#define GL_SRC_ALPHA 0x0302
#define GL_ONE_MINUS_SRC_ALPHA 0x0303
#define GL_COLOR_BUFFER_BIT 0x00004000
#define GL_TEXTURE_2D 0x0DE1
#define GL_TEXTURE0 0x84C0
#define GL_TEXTURE1 0x84C1
#define GL_RGBA8 0x8058
#define GL_RGBA 0x1908
#define GL_R8 0x8229
#define GL_RED 0x1903
#define GL_TEXTURE_MIN_FILTER 0x2801
#define GL_TEXTURE_MAG_FILTER 0x2800
#define GL_NEAREST 0x2600
#define GL_LINEAR 0x2601
#define GL_TEXTURE_WRAP_S 0x2802
#define GL_TEXTURE_WRAP_T 0x2803
#define GL_CLAMP_TO_EDGE 0x812F
#define GL_UNPACK_ALIGNMENT 0x0CF5
#define GL_RENDERER 0x1F01
#define GL_MAP_WRITE_BIT 0x0002
#define GL_MAP_INVALIDATE_BUFFER_BIT 0x0008
#define GL_MAP_UNSYNCHRONIZED_BIT 0x0020
#define GL_SYNC_GPU_COMMANDS_COMPLETE 0x9117
#define GL_SYNC_FLUSH_COMMANDS_BIT 0x0001
typedef void *GLsync;

typedef struct {
  float x, y, w, h;
  float c1[4];
  float c2[4];
  float bc[4];
  float radius, border_w, is_text, pad0;
  float u0, v0, u1, v1;
  float cx0, cy0, cx1, cy1;
} GpuInstance;

typedef UIFClip FClip;

typedef struct OfferTrack {
  struct WaylandBackend *w;
  struct wl_proxy *offer;
  char mime[64];
  char uri_mime[64];
} OfferTrack;

typedef struct WaylandBackend {
  int use_egl;
  int vsync;
  int width, height;  /* logical DIP size */
  int buf_w, buf_h;   /* logical size of currently allocated SHM/EGL buffers */
  float buf_scale;    /* scale of currently allocated SHM/EGL buffers */
  int phys_w, phys_h; /* physical buffer size = round(width * scale) */
  uint32_t scale120;
  uint32_t pending_scale120;
  float scale;
  float pending_scale;
  float scale_override;
  int pending_w, pending_h;
  int saved_normal_w, saved_normal_h;
  int configured;
  int should_close;
  int mouse_x, mouse_y, mouse_down, clicked, right_clicked;
  int decor_mode;
  int is_csd;
  int is_maximized;
  int scroll_y;
  int key_pressed;
  int mods;
  int text_len;
  char text_utf8[32];
  OfferTrack *dnd_offer;
  int dnd_active;
  int dnd_x, dnd_y;
  int dnd_dropped;
  uint32_t dnd_serial;
  char dnd_data[8192];
  int dnd_len;
  uint32_t last_serial;
  uint32_t ptr_enter_serial;
  int last_cursor;
  char detail[160];
  /* Native xdg_popup (OS popover extending outside main window) */
  struct wl_proxy *popup_surface;
  struct wl_proxy *popup_xdg_surface;
  struct wl_proxy *popup_xdg_popup;
  struct wl_proxy *popup_pool;
  struct wl_proxy *popup_buf;
  uint32_t *popup_shm_data;
  size_t popup_shm_size;
  CpuRenderer *popup_cpu;
  int popup_w, popup_h;
  int popup_buf_w, popup_buf_h;
  int popup_open;
  int popup_configured;
  int popup_pointer_inside;
  int popup_mx, popup_my;
  int popup_down, popup_clicked;
  /* Vulkan 1.0 presenter (wayland-vk) */
  int use_vk;
  VkWaylandCtx *vk;
  uint64_t prev_vk_hash;
  int prev_vk_cmd_count;
  int prev_vk_text_len;
  VkImgSpan *vk_img_spans;
  int vk_img_spans_cap;
  /* Wayland IME (zwp_text_input_v3) */
  struct wl_proxy *text_input_mgr;
  struct wl_proxy *text_input;
  int ime_active;
  int ime_x, ime_y, ime_w, ime_h;
  char ime_pending_commit[64];
  int ime_has_commit;
  char ime_pending_preedit[128];
  int ime_has_preedit;
  char ime_preedit_utf8[128];
  int ime_preedit_len;

  /* libxkbcommon */
  void *xkb_lib;
  void *xkb_ctx;
  void *xkb_keymap;
  void *xkb_state;
  void *(*p_xkb_context_new)(int);
  void (*p_xkb_context_unref)(void *);
  void *(*p_xkb_keymap_new_from_string)(void *, const char *, int, int);
  void (*p_xkb_keymap_unref)(void *);
  void *(*p_xkb_state_new)(void *);
  void (*p_xkb_state_unref)(void *);
  uint32_t (*p_xkb_state_update_mask)(void *, uint32_t, uint32_t, uint32_t, uint32_t, uint32_t,
                                      uint32_t);
  int (*p_xkb_state_key_get_utf8)(void *, uint32_t, char *, size_t);
  int (*p_xkb_state_mod_name_is_active)(void *, const char *, int);

  void *wl_lib;
  pfn_wl_display_connect wl_display_connect;
  pfn_wl_display_disconnect wl_display_disconnect;
  pfn_wl_display_dispatch wl_display_dispatch;
  pfn_wl_display_dispatch_pending wl_display_dispatch_pending;
  pfn_wl_display_prepare_read wl_display_prepare_read;
  pfn_wl_display_read_events wl_display_read_events;
  pfn_wl_display_cancel_read wl_display_cancel_read;
  pfn_wl_display_roundtrip wl_display_roundtrip;
  pfn_wl_display_flush wl_display_flush;
  pfn_wl_display_get_fd wl_display_get_fd;
  pfn_wl_proxy_add_listener wl_proxy_add_listener;
  pfn_wl_proxy_destroy wl_proxy_destroy;
  pfn_wl_proxy_get_version wl_proxy_get_version;
  pfn_wl_proxy_marshal_flags wl_proxy_marshal_flags;

  const struct wl_interface *iface_registry;
  const struct wl_interface *iface_compositor;
  const struct wl_interface *iface_shm;
  const struct wl_interface *iface_shm_pool;
  const struct wl_interface *iface_buffer;
  const struct wl_interface *iface_surface;
  const struct wl_interface *iface_seat;
  const struct wl_interface *iface_pointer;
  const struct wl_interface *iface_keyboard;
  const struct wl_interface *iface_callback;
  const struct wl_interface *iface_data_dev_mgr;
  const struct wl_interface *iface_data_dev;
  const struct wl_interface *iface_data_src;
  const struct wl_interface *iface_data_offer;
  const struct wl_interface *iface_output;
  WlWindowState st;
  int last_buf_scale;
  int has_frac_scale;
  struct {
    struct wl_proxy *proxy;
    uint32_t name;
    int scale;
    int entered;
  } outputs[16];
  int output_count;
  int frame_pending;
  struct wl_proxy *frame_cb;

  struct wl_display *display;
  struct wl_proxy *registry;
  struct wl_proxy *compositor;
  struct wl_proxy *shm;
  struct wl_proxy *xdg_wm_base;
  struct wl_proxy *surface;
  struct wl_proxy *xdg_surface;
  struct wl_proxy *xdg_toplevel;
  struct wl_proxy *seat;
  struct wl_proxy *pointer;
  struct wl_proxy *keyboard;

  /* HiDPI fractional scale & viewporter */
  struct wl_proxy *frac_mgr;
  struct wl_proxy *frac_scale;
  struct wl_proxy *viewporter;
  struct wl_proxy *viewport;
  struct wl_proxy *decor_mgr;
  struct wl_proxy *toplevel_decor;
  struct wl_proxy *icon_mgr;
  struct wl_proxy *toplevel_icon;
  struct wl_proxy *icon_pool;
  struct wl_proxy *icon_buf;
  int icon_fd;
  struct wl_proxy *cursor_mgr;
  struct wl_proxy *cursor_dev;

  /* Native Wayland Clipboard (wl_data_device_manager) */
  struct wl_proxy *data_dev_mgr;
  struct wl_proxy *data_device;
  struct wl_proxy *clip_source;
  char *clip_own_data;
  int clip_own_len;
  OfferTrack *sel_offer;
  OfferTrack *pending_offers[8];

  /* SHM path */
  CpuRenderer *cpu;
  int shm_fd;
  struct wl_proxy *shm_pool;
  uint8_t *shm_map;
  size_t shm_size;
  size_t shm_cap;
  int pending_resize;
  int shm_stride_bytes;
  struct wl_proxy *wl_buf[2];
  int buf_busy[2];
  int buf_init[2];
  int buf_has_dirty[2];
  int buf_dx0[2], buf_dy0[2], buf_dx1[2], buf_dy1[2];
  int first_frame;

  /* EGL + GLES3 GPU SDF path */
  void *wl_egl_lib;
  void *egl_lib;
  void *gles_lib;
  void *wl_egl_win;
  EGLDisplay egl_dpy;
  EGLContext egl_ctx;
  EGLSurface egl_surf;
  void *(*p_wl_egl_window_create)(struct wl_proxy *, int, int);
  void (*p_wl_egl_window_resize)(void *, int, int, int, int);
  void (*p_wl_egl_window_destroy)(void *);
  EGLBoolean (*p_eglSwapBuffers)(EGLDisplay, EGLSurface);
  EGLBoolean (*p_eglSwapInterval)(EGLDisplay, EGLint);
  EGLBoolean (*p_eglDestroySurface)(EGLDisplay, EGLSurface);
  EGLBoolean (*p_eglDestroyContext)(EGLDisplay, EGLContext);
  EGLBoolean (*p_eglTerminate)(EGLDisplay);
  EGLBoolean (*p_eglMakeCurrent)(EGLDisplay, EGLSurface, EGLSurface, EGLContext);

  void (*p_glViewport)(GLint, GLint, GLsizei, GLsizei);
  void (*p_glClearColor)(GLfloat, GLfloat, GLfloat, GLfloat);
  void (*p_glClear)(uint32_t);
  void (*p_glUseProgram)(GLuint);
  void (*p_glUniform2f)(GLint, GLfloat, GLfloat);
  void (*p_glUniform1i)(GLint, GLint);
  void (*p_glBindVertexArray)(GLuint);
  void (*p_glBindBuffer)(GLenum, GLuint);
  void (*p_glBufferData)(GLenum, GLsizeiptr, const void *, GLenum);
  void (*p_glDrawArraysInstanced)(GLenum, GLint, GLsizei, GLsizei);
  void (*p_glActiveTexture)(GLenum);
  void (*p_glBindTexture)(GLenum, GLuint);
  void (*p_glPixelStorei)(GLenum, GLint);
  void (*p_glTexImage2D)(GLenum, GLint, GLint, GLsizei, GLsizei, GLint, GLenum, GLenum,
                         const void *);
  void (*p_glTexSubImage2D)(GLenum, GLint, GLint, GLint, GLsizei, GLsizei, GLenum, GLenum,
                            const void *);

  void *(*p_glMapBufferRange)(GLenum, ptrdiff_t, GLsizeiptr, uint32_t);
  GLboolean (*p_glUnmapBuffer)(GLenum);
  GLsync (*p_glFenceSync)(GLenum, uint32_t);
  GLenum (*p_glClientWaitSync)(GLsync, uint32_t, uint64_t);
  void (*p_glDeleteSync)(GLsync);

  GLuint prog;
  GLuint vao[3];
  GLuint vbo[3];
  size_t vbo_cap[3];
  GLsync vbo_fence[3];
  int vbo_slot;
  GLuint font_tex;
  uint32_t uploaded_atlas_ver;
  int using_ft_atlas;
  GLint u_res;
  GLint u_font;
  GLint u_img;
  GLuint img_gl_tex[UI_MAX_TEXTURES];
  uint32_t img_gl_ver[UI_MAX_TEXTURES];
  void (*p_glGenTextures)(GLsizei, GLuint *);
  void (*p_glTexParameteri)(GLenum, GLenum, GLint);
  void (*p_glDeleteTextures)(GLsizei, const GLuint *);
  void (*p_glVertexAttribPointer)(GLuint, GLint, GLenum, GLboolean, GLsizei, const void *);
  EGLBoolean (*p_eglQuerySurface)(EGLDisplay, EGLSurface, EGLint, EGLint *);
  EGLBoolean (*p_eglSwapBuffersWithDamage)(EGLDisplay, EGLSurface, const EGLint *, EGLint);
  void (*p_glEnable)(GLenum);
  void (*p_glDisable)(GLenum);
  void (*p_glScissor)(GLint, GLint, GLsizei, GLsizei);
  int has_buffer_age;
  int egl_force_full;
  GpuInstance *inst_buf;
  int inst_cap;
  GpuInstance *prev_inst_buf;
  int prev_inst_cap;
  int prev_inst_count;
  GpuInstance *draw_inst_buf;
  int draw_inst_cap;
  struct {
    int x0, y0, x1, y1, valid;
  } egl_dirty_hist[4];
  int egl_dirty_head;
} WaylandBackend;

static void update_surface_viewport(WaylandBackend *w) {
  if (!w->surface)
    return;
  if (w->viewport) {
    if (w->width > 0 && w->height > 0) {
      w->wl_proxy_marshal_flags(w->viewport, 2 /* set_destination */, NULL, 1, 0, w->width,
                                w->height);
    }
  } else if (w->wl_proxy_get_version(w->surface) >= 3) {
    int iscale = (int)roundf(w->scale > 0.1f ? w->scale : 1.0f);
    if (iscale < 1)
      iscale = 1;
    if (iscale != w->last_buf_scale) {
      w->wl_proxy_marshal_flags(w->surface, 8 /* set_buffer_scale */, NULL,
                                w->wl_proxy_get_version(w->surface), 0, iscale);
      w->last_buf_scale = iscale;
    }
  }
}

static inline int wl_scaled_dim(int logical, float scale, uint32_t scale120, float scale_override) {
  int px = (scale_override <= 0.1f && scale120 > 0) ? ((logical * (int)scale120 + 60) / 120)
                                                    : (int)roundf((float)logical * scale);
  return px < 1 ? 1 : px;
}

/* Fractional scale listener */
static void on_frac_preferred_scale(void *data, struct wl_proxy *p, uint32_t scale120) {
  (void)p;
  WaylandBackend *w = (WaylandBackend *)data;
  if (w->scale_override > 0.1f)
    return;
  if (scale120 >= 60 && scale120 <= 480) {
    w->has_frac_scale = 1;
    w->pending_scale120 = scale120;
    w->pending_scale = (float)scale120 / 120.0f;
  }
}
static void (*frac_scale_listener[])(void) = {(void (*)(void))on_frac_preferred_scale};

static inline void ensure_inst_cap(WaylandBackend *w, int needed) {
  if (needed > w->inst_cap) {
    w->inst_cap = needed + 512;
    w->inst_buf = (GpuInstance *)realloc(w->inst_buf, (size_t)w->inst_cap * sizeof(GpuInstance));
  }
}

static void request_frame_callback(WaylandBackend *w);
static int create_shm_buffers(WaylandBackend *w);
void wayland_backend_close(WaylandBackend *w);
void wayland_popup_close(WaylandBackend *w);

#endif /* TIVEN_WL_ABI_H */
