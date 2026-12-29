#ifndef UI_COMMON_H
#define UI_COMMON_H

#include <stdint.h>
#include <stddef.h>

#ifdef __cplusplus
extern "C" {
#endif

/* DrawCmd kinds (strictly 40-byte pointer-free "noscan" struct) */
#define UI_CMD_RECT 0
#define UI_CMD_TEXT 1
#define UI_CMD_CLIP_PUSH 2
#define UI_CMD_CLIP_POP 3
#define UI_CMD_SCROLL_BLIT 4
#define UI_CMD_IMAGE 5
#define UI_CMD_LINE 6
#define UI_CMD_TEXT_SDF 7
#define UI_CMD_SHADOW 8
#define UI_CMD_GLASS 9

/* Font slot IDs (passed in DrawCmd.h for UI_CMD_TEXT) */
#define UI_FONT_SANS 0
#define UI_FONT_BOLD 1
#define UI_FONT_MONO 2

/* Special key codes (UIInputState.key_pressed) */
#define UI_KEY_ESC 27
#define UI_KEY_BACKSPACE 8
#define UI_KEY_ENTER 13
#define UI_KEY_TAB 9
#define UI_KEY_DELETE 127
#define UI_KEY_LEFT 1001
#define UI_KEY_RIGHT 1002
#define UI_KEY_HOME 1003
#define UI_KEY_END 1004
#define UI_KEY_UP 1005
#define UI_KEY_DOWN 1006
#define UI_KEY_F12 1012

/* Modifier bits (UIInputState.mods) */
#define UI_MOD_SHIFT 1
#define UI_MOD_CTRL 2
#define UI_MOD_ALT 4
#define UI_MOD_SUPER 8

/* Window decoration modes (decor_mode in ui_open) */
#define UI_DECOR_AUTO                                                                              \
  0 /* Request native OS SSD titlebar; auto-fallback to CSD if compositor lacks SSD */
#define UI_DECOR_CSD 1  /* Force built-in Client-Side Window Bar */
#define UI_DECOR_SSD 2  /* Prefer native OS Server-Side Window Bar */
#define UI_DECOR_NONE 3 /* Borderless window (no SSD and no CSD titlebar) */

/* Window control actions (ui_window_action) */
#define UI_WIN_MOVE 1
#define UI_WIN_MINIMIZE 2
#define UI_WIN_TOGGLE_MAX 3
#define UI_WIN_CLOSE 4

/* Wayland xdg_toplevel_resize_edge bitmask */
#define UI_EDGE_NONE 0
#define UI_EDGE_TOP 1
#define UI_EDGE_BOTTOM 2
#define UI_EDGE_LEFT 4
#define UI_EDGE_TOP_LEFT 5
#define UI_EDGE_BOTTOM_LEFT 6
#define UI_EDGE_RIGHT 8
#define UI_EDGE_TOP_RIGHT 9
#define UI_EDGE_BOTTOM_RIGHT 10

/* System cursor shapes (mapped to wp_cursor_shape_device_v1) */
#define UI_CURSOR_DEFAULT 0
#define UI_CURSOR_POINTER 1
#define UI_CURSOR_TEXT 2
#define UI_CURSOR_NS_RESIZE 3
#define UI_CURSOR_EW_RESIZE 4
#define UI_CURSOR_NWSE_RESIZE 5
#define UI_CURSOR_NESW_RESIZE 6

typedef struct {
  int32_t kind;
  float x, y, w, h;
  uint32_t color;        /* ARGB color (or tint for UI_CMD_IMAGE) */
  uint32_t color2;       /* gradient bottom color, text offset, or tex_id for UI_CMD_IMAGE */
  uint32_t border_color; /* border ARGB or text byte length */
  float radius;          /* corner radius (or scroll deltaY for SCROLL_BLIT) */
  float border_w;        /* border thickness */
} DrawCmd;

typedef struct {
  int32_t mouse_x; /* logical DIP coordinates */
  int32_t mouse_y;
  int32_t mouse_down;
  int32_t clicked;
  int32_t right_clicked;
  int32_t scroll_y;
  int32_t width; /* logical DIP window size */
  int32_t height;
  float scale; /* HiDPI scale factor (1.0, 1.25, 1.5, 2.0, ...) */
  int32_t resized;
  int32_t should_close;
  int32_t is_csd;       /* 1 if built-in CSD titlebar should be rendered */
  int32_t is_maximized; /* 1 if window is maximized */
  int32_t key_pressed;
  int32_t mods;
  int32_t text_len;
  char text_utf8[32];
  int32_t preedit_len;
  char preedit_utf8[128];
  int32_t dnd_active; /* 1 while dragging files/text over window */
  int32_t dnd_x;
  int32_t dnd_y;
  int32_t dnd_dropped; /* 1 when drop completed (call ui_dnd_take) */
} UIInputState;

typedef struct {
  int32_t dirty_tiles;
  int32_t total_tiles;
  int32_t scroll_saved_tiles;
  int32_t dirty_x, dirty_y, dirty_w, dirty_h;
  double render_ms;
  double present_ms;
} UIFrameStats;

/* Font engine (FreeType + HarfBuzz, OS font cache, lazy Fontconfig) */
void ui_font_init(void);
void ui_font_shutdown(void);
const char *ui_font_info(void);
void ui_measure_text(const char *utf8, int len, int font_id, int px_size, float *out_w,
                     float *out_h);

/* Shared RGBA texture cache (CPU + GPU) */
uint32_t ui_texture_create(int w, int h, const uint8_t *rgba);
int ui_texture_update(uint32_t tex_id, int w, int h, const uint8_t *rgba);
void ui_texture_destroy(uint32_t tex_id);
void ui_texture_shutdown(void);

/* CPU 64x32 tile renderer (persistent pthread pool, SIMD, scroll-blit) */
typedef struct CpuRenderer CpuRenderer;

CpuRenderer *cpu_renderer_create(int width, int height, int num_threads);
void cpu_renderer_destroy(CpuRenderer *r);
void cpu_renderer_resize(CpuRenderer *r, int width, int height);
void cpu_renderer_invalidate(CpuRenderer *r);
uint32_t *cpu_renderer_pixels(CpuRenderer *r, int *out_stride_px);
void cpu_renderer_render(CpuRenderer *r, const DrawCmd *cmds, int cmd_count,
                         const uint8_t *text_buf, int text_len, UIFrameStats *out_stats);
int cpu_renderer_save_ppm(const CpuRenderer *r, const char *path);

/* Hardware/workload backend auto-detection */
const char *ui_detect_optimal_backend(int workload, char *reason_buf, int reason_len);

/* Unified window/display backend API */
typedef struct UIBackend UIBackend;

UIBackend *ui_open(const char *backend_name, int width, int height, const char *title, int threads,
                   int vsync, float scale_override, int decor_mode, int resizable, char *err_buf,
                   int err_buf_len);
void ui_close(UIBackend *b);
void ui_poll(UIBackend *b, UIInputState *out_input);
int ui_frame_ready(UIBackend *b);
void ui_wait_events(UIBackend *b, int timeout_ms);
void ui_set_vsync(UIBackend *b, int vsync);
void ui_render(UIBackend *b, const DrawCmd *cmds, int cmd_count, const uint8_t *text_buf,
               int text_len, UIFrameStats *out_stats);
const char *ui_backend_detail(UIBackend *b);
int ui_save_screenshot_ppm(UIBackend *b, const char *path);
void ui_window_action(UIBackend *b, int action);
void ui_window_resize(UIBackend *b, int edges);
void ui_set_cursor(UIBackend *b, int cursor_shape);

/* Wayland clipboard and drag-and-drop (UTF-8) */
int ui_clipboard_set(UIBackend *b, const char *utf8, int len);
int ui_clipboard_get(UIBackend *b, char *out_buf, int out_cap);
int ui_dnd_take(UIBackend *b, char *out_buf, int out_cap);

/* Native OS popup window (Wayland xdg_popup: extends outside main window bounds) */
int ui_popup_open(UIBackend *b, int anchor_x, int anchor_y, int anchor_w, int anchor_h, int popup_w,
                  int popup_h);
void ui_popup_close(UIBackend *b);
int ui_popup_is_open(UIBackend *b);
void ui_popup_poll(UIBackend *b, UIInputState *out_input);
void ui_popup_render(UIBackend *b, const DrawCmd *cmds, int cmd_count, const uint8_t *text_buf,
                     int text_len);

/* Native Wayland IME (zwp_text_input_v3) */
void ui_ime_set_active(UIBackend *b, int active, int x, int y, int w, int h);

/* Window metadata and icon (Wayland app_id / xdg_toplevel_icon_v1, X11 _NET_WM_ICON) */
void ui_set_app_id(UIBackend *b, const char *app_id);
void ui_set_window_icon(UIBackend *b, int w, int h, const uint8_t *rgba);
void ui_set_window_title(UIBackend *b, const char *title);
void ui_set_min_size(UIBackend *b, int min_w, int min_h);
void ui_set_max_size(UIBackend *b, int max_w, int max_h);
void ui_set_resizable(UIBackend *b, int resizable);

#ifdef __cplusplus
}
#endif

#endif /* UI_COMMON_H */
