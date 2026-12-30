/* Windows Win32 GDI/DIB backend. */
#ifdef _WIN32
#define UNICODE
#define _UNICODE
#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#include <windows.h>
#include <shellapi.h>
#include <dwmapi.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "../common/ui_common.h"

#ifndef DWMWA_USE_IMMERSIVE_DARK_MODE
#define DWMWA_USE_IMMERSIVE_DARK_MODE 20
#endif

typedef struct Win32Backend {
  HWND hwnd;
  HDC hdc;
  HICON app_icon;
  CpuRenderer *cpu;
  int width, height;  /* logical DIP */
  int phys_w, phys_h; /* physical px */
  int min_w, min_h;
  int max_w, max_h;
  int resizable;
  float scale;
  float scale_override;
  int decor_mode;
  int is_csd;
  int is_maximized;
  int first_frame;
  int threads;
  int mouse_x, mouse_y, mouse_down, clicked, right_clicked, scroll_y;
  int key_pressed, mods, text_len, should_close, destroyed, resized;
  char text_utf8[32];
  int dnd_dropped;
  char dnd_buf[2048];
  HCURSOR cur_handle;
  int cur_shape;
  char detail[160];

  /* Native floating WS_POPUP */
  HWND popup_hwnd;
  HDC popup_hdc;
  CpuRenderer *popup_cpu;
  int popup_open;
  int popup_w, popup_h;
  int popup_mx, popup_my, popup_down, popup_clicked, popup_rclicked;
} Win32Backend;

static double win32_now_ms(void) {
  static LARGE_INTEGER freq = {0};
  if (freq.QuadPart == 0)
    QueryPerformanceFrequency(&freq);
  LARGE_INTEGER now;
  QueryPerformanceCounter(&now);
  return (double)now.QuadPart * 1000.0 / (double)freq.QuadPart;
}

static void win32_enable_dpi_awareness(void) {
  HMODULE u32 = GetModuleHandleW(L"user32.dll");
  if (u32) {
    typedef BOOL(WINAPI * PFN_SetProcessDpiAwarenessContext)(HANDLE);
    PFN_SetProcessDpiAwarenessContext fn =
        (PFN_SetProcessDpiAwarenessContext)(void *)GetProcAddress(u32,
                                                                  "SetProcessDpiAwarenessContext");
    if (fn) {
      fn((HANDLE)(intptr_t)-4); /* DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 */
      return;
    }
  }
  SetProcessDPIAware();
}

static float win32_query_dpi_scale(HWND hwnd) {
  HMODULE u32 = GetModuleHandleW(L"user32.dll");
  if (u32 && hwnd) {
    typedef UINT(WINAPI * PFN_GetDpiForWindow)(HWND);
    PFN_GetDpiForWindow fn = (PFN_GetDpiForWindow)(void *)GetProcAddress(u32, "GetDpiForWindow");
    if (fn) {
      UINT dpi = fn(hwnd);
      if (dpi >= 96)
        return (float)dpi / 96.0f;
    }
  }
  return 1.0f;
}

static LRESULT CALLBACK win32_popup_wndproc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
  Win32Backend *w = (Win32Backend *)GetWindowLongPtrW(hwnd, GWLP_USERDATA);
  if (!w)
    return DefWindowProcW(hwnd, msg, wp, lp);
  switch (msg) {
  case WM_MOUSEMOVE:
    w->popup_mx = (int)((float)(short)LOWORD(lp) / w->scale);
    w->popup_my = (int)((float)(short)HIWORD(lp) / w->scale);
    return 0;
  case WM_LBUTTONDOWN:
    w->popup_down = 1;
    return 0;
  case WM_LBUTTONUP:
    if (w->popup_down)
      w->popup_clicked = 1;
    w->popup_down = 0;
    return 0;
  case WM_RBUTTONUP:
    w->popup_rclicked = 1;
    return 0;
  case WM_KILLFOCUS:
  case WM_CLOSE:
    w->popup_open = 0;
    ShowWindow(hwnd, SW_HIDE);
    return 0;
  }
  return DefWindowProcW(hwnd, msg, wp, lp);
}

static void win32_client_to_window_size(Win32Backend *w, int log_w, int log_h, LONG *out_w,
                                        LONG *out_h) {
  float sc = w->scale > 0.1f ? w->scale : 1.0f;
  RECT rc = {0, 0, (LONG)roundf((float)log_w * sc), (LONG)roundf((float)log_h * sc)};
  if (!w->is_csd && w->hwnd) {
    DWORD style = (DWORD)GetWindowLongPtrW(w->hwnd, GWL_STYLE);
    HMODULE u32 = GetModuleHandleW(L"user32.dll");
    typedef BOOL(WINAPI * PFN_AdjustWindowRectExForDpi)(LPRECT, DWORD, BOOL, DWORD, UINT);
    PFN_AdjustWindowRectExForDpi adj_dpi =
        u32 ? (PFN_AdjustWindowRectExForDpi)(void *)GetProcAddress(u32, "AdjustWindowRectExForDpi")
            : NULL;
    if (adj_dpi) {
      UINT dpi = (UINT)roundf(sc * 96.0f);
      if (dpi < 96)
        dpi = 96;
      adj_dpi(&rc, style, FALSE, 0, dpi);
    } else {
      AdjustWindowRect(&rc, style, FALSE);
    }
  }
  *out_w = rc.right - rc.left;
  *out_h = rc.bottom - rc.top;
}

static LRESULT CALLBACK win32_wndproc(HWND hwnd, UINT msg, WPARAM wp, LPARAM lp) {
  Win32Backend *w = (Win32Backend *)GetWindowLongPtrW(hwnd, GWLP_USERDATA);
  if (!w)
    return DefWindowProcW(hwnd, msg, wp, lp);
  switch (msg) {
  case WM_CLOSE:
    w->should_close = 1;
    return 0;
  case WM_DESTROY:
    w->destroyed = 1;
    w->should_close = 1;
    return 0;
  case WM_GETMINMAXINFO: {
    MINMAXINFO *mmi = (MINMAXINFO *)lp;
    int mw = w->resizable ? w->min_w : w->width;
    int mh = w->resizable ? w->min_h : w->height;
    int xw = w->resizable ? w->max_w : w->width;
    int xh = w->resizable ? w->max_h : w->height;
    if (mw > 0 || mh > 0) {
      LONG fw = 0, fh = 0;
      win32_client_to_window_size(w, mw > 0 ? mw : 1, mh > 0 ? mh : 1, &fw, &fh);
      if (mw > 0)
        mmi->ptMinTrackSize.x = fw;
      if (mh > 0)
        mmi->ptMinTrackSize.y = fh;
    }
    if (xw > 0 || xh > 0) {
      LONG fw = 0, fh = 0;
      win32_client_to_window_size(w, xw > 0 ? xw : 1, xh > 0 ? xh : 1, &fw, &fh);
      if (xw > 0)
        mmi->ptMaxTrackSize.x = fw;
      if (xh > 0)
        mmi->ptMaxTrackSize.y = fh;
    }
    return 0;
  }
  case WM_ERASEBKGND:
    return 1; /* prevent white GDI flicker on resize */
  case WM_PAINT: {
    PAINTSTRUCT ps;
    HDC pdc = BeginPaint(hwnd, &ps);
    if (w->cpu && pdc) {
      int stride_px = 0;
      const uint32_t *px = cpu_renderer_pixels(w->cpu, &stride_px);
      if (px) {
        BITMAPINFO bmi;
        memset(&bmi, 0, sizeof(bmi));
        bmi.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
        bmi.bmiHeader.biWidth = stride_px;
        bmi.bmiHeader.biHeight = -w->phys_h;
        bmi.bmiHeader.biPlanes = 1;
        bmi.bmiHeader.biBitCount = 32;
        bmi.bmiHeader.biCompression = BI_RGB;
        SetDIBitsToDevice(pdc, 0, 0, (DWORD)w->phys_w, (DWORD)w->phys_h, 0, 0, 0, (UINT)w->phys_h,
                          px, &bmi, DIB_RGB_COLORS);
      }
    }
    EndPaint(hwnd, &ps);
    return 0;
  }
  case WM_SETCURSOR:
    if (LOWORD(lp) == HTCLIENT && w->cur_handle) {
      SetCursor(w->cur_handle);
      return TRUE;
    }
    break;
  case WM_SIZE: {
    int pw = LOWORD(lp), ph = HIWORD(lp);
    w->is_maximized = (wp == SIZE_MAXIMIZED) ? 1 : 0;
    if (pw > 0 && ph > 0 && (pw != w->phys_w || ph != w->phys_h)) {
      w->phys_w = pw;
      w->phys_h = ph;
      w->width = (int)roundf((float)pw / w->scale);
      w->height = (int)roundf((float)ph / w->scale);
      w->resized = 1;
      w->first_frame = 1;
      if (w->cpu)
        cpu_renderer_resize(w->cpu, pw, ph);
    }
    return 0;
  }
  case WM_MOUSEMOVE:
    w->mouse_x = (int)((float)(short)LOWORD(lp) / w->scale);
    w->mouse_y = (int)((float)(short)HIWORD(lp) / w->scale);
    return 0;
  case WM_LBUTTONDOWN:
    w->mouse_x = (int)((float)(short)LOWORD(lp) / w->scale);
    w->mouse_y = (int)((float)(short)HIWORD(lp) / w->scale);
    w->mouse_down = 1;
    SetCapture(hwnd);
    if (w->popup_open) {
      w->popup_open = 0;
      if (w->popup_hwnd)
        ShowWindow(w->popup_hwnd, SW_HIDE);
    }
    return 0;
  case WM_LBUTTONUP:
    w->mouse_x = (int)((float)(short)LOWORD(lp) / w->scale);
    w->mouse_y = (int)((float)(short)HIWORD(lp) / w->scale);
    if (w->mouse_down)
      w->clicked = 1;
    w->mouse_down = 0;
    ReleaseCapture();
    return 0;
  case WM_RBUTTONUP:
    w->mouse_x = (int)((float)(short)LOWORD(lp) / w->scale);
    w->mouse_y = (int)((float)(short)HIWORD(lp) / w->scale);
    w->right_clicked = 1;
    return 0;
  case WM_MOUSEWHEEL:
    w->scroll_y += -(int)((GET_WHEEL_DELTA_WPARAM(wp) * 44) / WHEEL_DELTA);
    return 0;
  case WM_DROPFILES: {
    HDROP hdrop = (HDROP)wp;
    UINT count = DragQueryFileW(hdrop, 0xFFFFFFFF, NULL, 0);
    size_t pos = 0;
    w->dnd_buf[0] = '\0';
    for (UINT i = 0; i < count && pos + 8 < sizeof(w->dnd_buf); i++) {
      wchar_t wpath[MAX_PATH];
      if (DragQueryFileW(hdrop, i, wpath, MAX_PATH) > 0) {
        char u8[MAX_PATH * 3];
        int n = WideCharToMultiByte(CP_UTF8, 0, wpath, -1, u8, (int)sizeof(u8), NULL, NULL);
        if (n > 1) {
          int written =
              snprintf(w->dnd_buf + pos, sizeof(w->dnd_buf) - pos, "%s%s", pos > 0 ? "\n" : "", u8);
          if (written > 0)
            pos += (size_t)written;
        }
      }
    }
    DragFinish(hdrop);
    if (pos > 0)
      w->dnd_dropped = 1;
    return 0;
  }
  case WM_CHAR:
    /* Ignore control characters (Ctrl+A..Z produce 1..26) */
    if (wp >= 32 && wp != 127 && w->text_len < 28) {
      wchar_t wc = (wchar_t)wp;
      int n = WideCharToMultiByte(CP_UTF8, 0, &wc, 1, w->text_utf8 + w->text_len, 4, NULL, NULL);
      if (n > 0)
        w->text_len += n;
    }
    return 0;
  case WM_KEYDOWN:
  case WM_SYSKEYDOWN: {
    w->mods = ((GetKeyState(VK_SHIFT) & 0x8000) ? UI_MOD_SHIFT : 0) |
              ((GetKeyState(VK_CONTROL) & 0x8000) ? UI_MOD_CTRL : 0) |
              ((GetKeyState(VK_MENU) & 0x8000) ? UI_MOD_ALT : 0) |
              (((GetKeyState(VK_LWIN) | GetKeyState(VK_RWIN)) & 0x8000) ? UI_MOD_SUPER : 0);
    switch (wp) {
    case VK_ESCAPE:
      w->key_pressed = UI_KEY_ESC;
      break;
    case VK_BACK:
      w->key_pressed = UI_KEY_BACKSPACE;
      break;
    case VK_RETURN:
      w->key_pressed = UI_KEY_ENTER;
      break;
    case VK_TAB:
      w->key_pressed = UI_KEY_TAB;
      break;
    case VK_DELETE:
      w->key_pressed = UI_KEY_DELETE;
      break;
    case VK_LEFT:
      w->key_pressed = UI_KEY_LEFT;
      break;
    case VK_RIGHT:
      w->key_pressed = UI_KEY_RIGHT;
      break;
    case VK_UP:
      w->key_pressed = UI_KEY_UP;
      break;
    case VK_DOWN:
      w->key_pressed = UI_KEY_DOWN;
      break;
    case VK_HOME:
      w->key_pressed = UI_KEY_HOME;
      break;
    case VK_END:
      w->key_pressed = UI_KEY_END;
      break;
    case VK_F12:
      w->key_pressed = UI_KEY_F12;
      break;
    default:
      if (msg == WM_SYSKEYDOWN && wp == VK_F4 && (GetKeyState(VK_MENU) & 0x8000)) {
        return DefWindowProcW(hwnd, msg, wp, lp);
      }
      if (w->mods & (UI_MOD_CTRL | UI_MOD_ALT | UI_MOD_SUPER)) {
        if (wp >= 'A' && wp <= 'Z') {
          w->key_pressed = (int)(wp - 'A' + 'a');
        } else if (wp >= '0' && wp <= '9') {
          w->key_pressed = (int)wp;
        }
      }
      break;
    }
    return 0;
  }
  }
  return DefWindowProcW(hwnd, msg, wp, lp);
}

Win32Backend *win32_backend_open(int width, int height, const char *title, int threads,
                                 float scale_override, int decor_mode, int resizable, char *err,
                                 int err_len) {
  win32_enable_dpi_awareness();

  HINSTANCE hinst = GetModuleHandleW(NULL);
  WNDCLASSW wc;
  memset(&wc, 0, sizeof(wc));
  wc.lpfnWndProc = win32_wndproc;
  wc.hInstance = hinst;
  wc.lpszClassName = L"TivenWin32Class";
  wc.hCursor = LoadCursorW(NULL, IDC_ARROW);
  RegisterClassW(&wc);

  WNDCLASSW pwc;
  memset(&pwc, 0, sizeof(pwc));
  pwc.lpfnWndProc = win32_popup_wndproc;
  pwc.hInstance = hinst;
  pwc.lpszClassName = L"TivenWin32PopupClass";
  pwc.hCursor = LoadCursorW(NULL, IDC_ARROW);
  RegisterClassW(&pwc);

  Win32Backend *w = (Win32Backend *)calloc(1, sizeof(Win32Backend));
  if (!w)
    return NULL;
  w->width = width;
  w->height = height;
  w->resizable = resizable ? 1 : 0;
  w->scale_override = scale_override;
  w->decor_mode = decor_mode;
  w->is_csd = (decor_mode == UI_DECOR_CSD) ? 1 : 0;
  w->threads = threads > 0 ? threads : 4;
  w->cur_handle = LoadCursorW(NULL, IDC_ARROW);

  wchar_t wtitle[160] = L"tiven";
  if (title)
    MultiByteToWideChar(CP_UTF8, 0, title, -1, wtitle, 160);

  DWORD style =
      w->is_csd
          ? (WS_POPUP | WS_THICKFRAME | WS_MINIMIZEBOX | WS_MAXIMIZEBOX | WS_SYSMENU | WS_VISIBLE)
          : (WS_OVERLAPPEDWINDOW | WS_VISIBLE);
  if (!w->resizable) {
    style &= ~(DWORD)(WS_THICKFRAME | WS_MAXIMIZEBOX);
  }

  RECT rc = {0, 0, width, height};
  if (!w->is_csd)
    AdjustWindowRect(&rc, style, FALSE);

  w->hwnd = CreateWindowExW(0, wc.lpszClassName, wtitle, style, CW_USEDEFAULT, CW_USEDEFAULT,
                            rc.right - rc.left, rc.bottom - rc.top, NULL, NULL, hinst, NULL);
  if (!w->hwnd) {
    snprintf(err, (size_t)err_len, "CreateWindowExW failed (err=%lu)",
             (unsigned long)GetLastError());
    free(w);
    return NULL;
  }

  w->scale = (scale_override > 0.1f) ? scale_override : win32_query_dpi_scale(w->hwnd);
  if (w->scale != 1.0f) {
    RECT r2 = {0, 0, (LONG)roundf((float)width * w->scale), (LONG)roundf((float)height * w->scale)};
    if (!w->is_csd)
      AdjustWindowRect(&r2, style, FALSE);
    SetWindowPos(w->hwnd, NULL, 0, 0, r2.right - r2.left, r2.bottom - r2.top,
                 SWP_NOMOVE | SWP_NOZORDER);
  }

  /* Enable Windows 10/11 Immersive Dark Titlebar */
  BOOL dark = TRUE;
  DwmSetWindowAttribute(w->hwnd, DWMWA_USE_IMMERSIVE_DARK_MODE, &dark, sizeof(dark));
  DragAcceptFiles(w->hwnd, TRUE);

  RECT cr;
  GetClientRect(w->hwnd, &cr);
  w->phys_w = (cr.right - cr.left) > 0 ? (cr.right - cr.left) : width;
  w->phys_h = (cr.bottom - cr.top) > 0 ? (cr.bottom - cr.top) : height;
  w->width = (int)roundf((float)w->phys_w / w->scale);
  w->height = (int)roundf((float)w->phys_h / w->scale);

  SetWindowLongPtrW(w->hwnd, GWLP_USERDATA, (LONG_PTR)w);
  w->hdc = GetDC(w->hwnd);
  w->first_frame = 1;
  w->cpu = cpu_renderer_create(w->phys_w, w->phys_h, w->threads);
  if (!w->cpu) {
    snprintf(err, (size_t)err_len, "CPU renderer creation failed");
    if (w->hdc)
      ReleaseDC(w->hwnd, w->hdc);
    DestroyWindow(w->hwnd);
    free(w);
    return NULL;
  }
  snprintf(w->detail, sizeof(w->detail),
           "Windows Win32 GDI Dirty-DIB (64x32 tiles, %dT SIMD, %.2fx DPI)", w->threads, w->scale);
  return w;
}

void win32_backend_poll(Win32Backend *w, UIInputState *out) {
  MSG msg;
  while (PeekMessageW(&msg, NULL, 0, 0, PM_REMOVE)) {
    TranslateMessage(&msg);
    DispatchMessageW(&msg);
  }
  out->mouse_x = w->mouse_x;
  out->mouse_y = w->mouse_y;
  out->mouse_down = w->mouse_down;
  out->clicked = w->clicked;
  out->right_clicked = w->right_clicked;
  out->scroll_y = w->scroll_y;
  out->width = w->width;
  out->height = w->height;
  out->scale = w->scale;
  out->resized = w->resized;
  out->should_close = (w->should_close || w->destroyed) ? 1 : 0;
  w->should_close = 0;
  out->is_csd = w->is_csd;
  out->is_maximized = w->is_maximized;
  out->key_pressed = w->key_pressed;
  out->mods = w->mods;
  out->text_len = w->text_len;
  out->dnd_dropped = w->dnd_dropped;
  if (w->text_len > 0)
    memcpy(out->text_utf8, w->text_utf8, (size_t)w->text_len);
  w->clicked = w->right_clicked = w->scroll_y = w->key_pressed = w->text_len = w->resized = 0;
}

void win32_backend_wait(Win32Backend *w, int timeout_ms) {
  (void)w;
  if (timeout_ms <= 0)
    return;
  MsgWaitForMultipleObjects(0, NULL, FALSE, (DWORD)timeout_ms, QS_ALLINPUT);
}

void win32_backend_render(Win32Backend *w, const DrawCmd *cmds, int cmd_count,
                          const uint8_t *text_buf, int text_len, UIFrameStats *out_stats) {
  if (!w || !w->cpu)
    return;
  cpu_renderer_render(w->cpu, cmds, cmd_count, text_buf, text_len, out_stats);
  if (!w->first_frame && out_stats && out_stats->dirty_w <= 0 && out_stats->dirty_h <= 0) {
    out_stats->present_ms = 0.0;
    return;
  }
  double p0 = win32_now_ms();
  int stride_px = 0;
  const uint32_t *px = cpu_renderer_pixels(w->cpu, &stride_px);
  if (!px || !w->hdc)
    return;

  BITMAPINFO bmi;
  memset(&bmi, 0, sizeof(bmi));
  bmi.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
  bmi.bmiHeader.biWidth = stride_px;
  bmi.bmiHeader.biHeight = -w->phys_h; /* top-down 32bpp BGRA/XRGB DIB */
  bmi.bmiHeader.biPlanes = 1;
  bmi.bmiHeader.biBitCount = 32;
  bmi.bmiHeader.biCompression = BI_RGB;

  if (!w->first_frame && out_stats && out_stats->dirty_w > 0 && out_stats->dirty_h > 0 &&
      (out_stats->dirty_w < w->phys_w || out_stats->dirty_h < w->phys_h)) {
    int dx = out_stats->dirty_x;
    int dy = out_stats->dirty_y;
    int dw = out_stats->dirty_w;
    int dh = out_stats->dirty_h;
    /* Blit the dirty bounding box into the Win32 window DC. */
    SetDIBitsToDevice(w->hdc, dx, dy, (DWORD)dw, (DWORD)dh, dx, w->phys_h - (dy + dh), 0,
                      (UINT)w->phys_h, px, &bmi, DIB_RGB_COLORS);
  } else {
    SetDIBitsToDevice(w->hdc, 0, 0, (DWORD)w->phys_w, (DWORD)w->phys_h, 0, 0, 0, (UINT)w->phys_h,
                      px, &bmi, DIB_RGB_COLORS);
  }
  w->first_frame = 0;
  if (out_stats)
    out_stats->present_ms = win32_now_ms() - p0;
}

void win32_backend_close(Win32Backend *w) {
  if (!w)
    return;
  if (w->popup_cpu)
    cpu_renderer_destroy(w->popup_cpu);
  if (w->popup_hdc && w->popup_hwnd)
    ReleaseDC(w->popup_hwnd, w->popup_hdc);
  if (w->popup_hwnd)
    DestroyWindow(w->popup_hwnd);
  if (w->cpu)
    cpu_renderer_destroy(w->cpu);
  if (w->hdc && w->hwnd)
    ReleaseDC(w->hwnd, w->hdc);
  if (w->hwnd)
    DestroyWindow(w->hwnd);
  if (w->app_icon)
    DestroyIcon(w->app_icon);
  free(w);
}

const char *win32_backend_detail(Win32Backend *w) { return w ? w->detail : ""; }

int win32_backend_save_ppm(Win32Backend *w, const char *path) {
  return (w && w->cpu) ? cpu_renderer_save_ppm(w->cpu, path) : -1;
}

void win32_window_action(Win32Backend *w, int action) {
  if (!w || !w->hwnd)
    return;
  switch (action) {
  case UI_WIN_MOVE:
    ReleaseCapture();
    SendMessageW(w->hwnd, WM_NCLBUTTONDOWN, HTCAPTION, 0);
    break;
  case UI_WIN_MINIMIZE:
    ShowWindow(w->hwnd, SW_MINIMIZE);
    break;
  case UI_WIN_TOGGLE_MAX:
    if (!w->resizable)
      break;
    ShowWindow(w->hwnd, IsZoomed(w->hwnd) ? SW_RESTORE : SW_MAXIMIZE);
    break;
  case UI_WIN_CLOSE:
    w->should_close = 1;
    break;
  }
}

void win32_window_resize(Win32Backend *w, int edges) {
  if (!w || !w->hwnd || edges == UI_EDGE_NONE || !w->resizable)
    return;
  WPARAM dir = 0;
  switch (edges) {
  case UI_EDGE_LEFT:
    dir = WMSZ_LEFT;
    break;
  case UI_EDGE_RIGHT:
    dir = WMSZ_RIGHT;
    break;
  case UI_EDGE_TOP:
    dir = WMSZ_TOP;
    break;
  case UI_EDGE_BOTTOM:
    dir = WMSZ_BOTTOM;
    break;
  case UI_EDGE_TOP_LEFT:
    dir = WMSZ_TOPLEFT;
    break;
  case UI_EDGE_TOP_RIGHT:
    dir = WMSZ_TOPRIGHT;
    break;
  case UI_EDGE_BOTTOM_LEFT:
    dir = WMSZ_BOTTOMLEFT;
    break;
  case UI_EDGE_BOTTOM_RIGHT:
    dir = WMSZ_BOTTOMRIGHT;
    break;
  default:
    return;
  }
  ReleaseCapture();
  SendMessageW(w->hwnd, WM_SYSCOMMAND, SC_SIZE | dir, 0);
}

void win32_set_cursor(Win32Backend *w, int cursor_shape) {
  if (!w || w->cur_shape == cursor_shape)
    return;
  w->cur_shape = cursor_shape;
  LPCWSTR idc = IDC_ARROW;
  switch (cursor_shape) {
  case UI_CURSOR_POINTER:
    idc = IDC_HAND;
    break;
  case UI_CURSOR_TEXT:
    idc = IDC_IBEAM;
    break;
  case UI_CURSOR_NS_RESIZE:
    idc = IDC_SIZENS;
    break;
  case UI_CURSOR_EW_RESIZE:
    idc = IDC_SIZEWE;
    break;
  case UI_CURSOR_NWSE_RESIZE:
    idc = IDC_SIZENWSE;
    break;
  case UI_CURSOR_NESW_RESIZE:
    idc = IDC_SIZENESW;
    break;
  default:
    idc = IDC_ARROW;
    break;
  }
  w->cur_handle = LoadCursorW(NULL, idc);
  SetCursor(w->cur_handle);
}

int win32_clipboard_set(Win32Backend *w, const char *utf8, int len) {
  if (!w || !utf8 || len <= 0)
    return -1;
  int wlen = MultiByteToWideChar(CP_UTF8, 0, utf8, len, NULL, 0);
  if (wlen <= 0)
    return -1;
  HGLOBAL hmem = GlobalAlloc(GMEM_MOVEABLE, (size_t)(wlen + 1) * sizeof(wchar_t));
  if (!hmem)
    return -1;
  wchar_t *dst = (wchar_t *)GlobalLock(hmem);
  if (!dst) {
    GlobalFree(hmem);
    return -1;
  }
  MultiByteToWideChar(CP_UTF8, 0, utf8, len, dst, wlen);
  dst[wlen] = 0;
  GlobalUnlock(hmem);
  if (!OpenClipboard(w->hwnd)) {
    GlobalFree(hmem);
    return -1;
  }
  EmptyClipboard();
  if (!SetClipboardData(CF_UNICODETEXT, hmem)) {
    GlobalFree(hmem);
    CloseClipboard();
    return -1;
  }
  CloseClipboard();
  return 0;
}

int win32_clipboard_get(Win32Backend *w, char *out_buf, int out_cap) {
  if (!w || !out_buf || out_cap <= 1)
    return 0;
  if (!OpenClipboard(w->hwnd))
    return 0;
  HANDLE hdata = GetClipboardData(CF_UNICODETEXT);
  int res = 0;
  if (hdata) {
    const wchar_t *src = (const wchar_t *)GlobalLock(hdata);
    if (src) {
      int n = WideCharToMultiByte(CP_UTF8, 0, src, -1, out_buf, out_cap, NULL, NULL);
      if (n > 1)
        res = n - 1;
      GlobalUnlock(hdata);
    }
  }
  CloseClipboard();
  out_buf[res] = '\0';
  return res;
}

int win32_dnd_take(Win32Backend *w, char *out_buf, int out_cap) {
  if (!w || !w->dnd_dropped || !out_buf || out_cap <= 1)
    return 0;
  w->dnd_dropped = 0;
  int n = (int)strlen(w->dnd_buf);
  if (n >= out_cap)
    n = out_cap - 1;
  memcpy(out_buf, w->dnd_buf, (size_t)n);
  out_buf[n] = '\0';
  w->dnd_buf[0] = '\0';
  return n;
}

int win32_popup_open(Win32Backend *w, int ax, int ay, int aw, int ah, int pw, int ph) {
  (void)aw;
  if (!w || !w->hwnd || pw <= 0 || ph <= 0)
    return 0;
  POINT pt = {(LONG)roundf((float)ax * w->scale), (LONG)roundf((float)(ay + ah) * w->scale)};
  ClientToScreen(w->hwnd, &pt);
  int phys_pw = (int)roundf((float)pw * w->scale);
  int phys_ph = (int)roundf((float)ph * w->scale);

  if (!w->popup_hwnd) {
    w->popup_hwnd =
        CreateWindowExW(WS_EX_TOPMOST | WS_EX_TOOLWINDOW, L"TivenWin32PopupClass", L"", WS_POPUP,
                        pt.x, pt.y, phys_pw, phys_ph, w->hwnd, NULL, GetModuleHandleW(NULL), NULL);
    if (!w->popup_hwnd)
      return 0;
    SetWindowLongPtrW(w->popup_hwnd, GWLP_USERDATA, (LONG_PTR)w);
    w->popup_hdc = GetDC(w->popup_hwnd);
  } else {
    SetWindowPos(w->popup_hwnd, HWND_TOPMOST, pt.x, pt.y, phys_pw, phys_ph, SWP_NOACTIVATE);
  }

  if (!w->popup_cpu) {
    w->popup_cpu = cpu_renderer_create(phys_pw, phys_ph, 1);
  } else if (w->popup_w != phys_pw || w->popup_h != phys_ph) {
    cpu_renderer_resize(w->popup_cpu, phys_pw, phys_ph);
  }
  w->popup_w = phys_pw;
  w->popup_h = phys_ph;
  w->popup_open = 1;
  w->popup_clicked = w->popup_rclicked = w->popup_down = 0;
  ShowWindow(w->popup_hwnd, SW_SHOWNOACTIVATE);
  return 1;
}

void win32_popup_close(Win32Backend *w) {
  if (!w)
    return;
  w->popup_open = 0;
  if (w->popup_hwnd)
    ShowWindow(w->popup_hwnd, SW_HIDE);
}

int win32_popup_is_open(Win32Backend *w) { return w ? w->popup_open : 0; }

void win32_popup_poll(Win32Backend *w, UIInputState *out) {
  if (!w || !out)
    return;
  out->mouse_x = w->popup_mx;
  out->mouse_y = w->popup_my;
  out->mouse_down = w->popup_down;
  out->clicked = w->popup_clicked;
  out->right_clicked = w->popup_rclicked;
  out->width = (int)roundf((float)w->popup_w / w->scale);
  out->height = (int)roundf((float)w->popup_h / w->scale);
  out->scale = w->scale;
  w->popup_clicked = w->popup_rclicked = 0;
}

void win32_popup_render(Win32Backend *w, const DrawCmd *cmds, int cmd_count,
                        const uint8_t *text_buf, int text_len) {
  if (!w || !w->popup_open || !w->popup_cpu || !w->popup_hdc)
    return;
  UIFrameStats st;
  cpu_renderer_render(w->popup_cpu, cmds, cmd_count, text_buf, text_len, &st);
  int stride_px = 0;
  const uint32_t *px = cpu_renderer_pixels(w->popup_cpu, &stride_px);
  if (!px)
    return;
  BITMAPINFO bmi;
  memset(&bmi, 0, sizeof(bmi));
  bmi.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
  bmi.bmiHeader.biWidth = stride_px;
  bmi.bmiHeader.biHeight = -w->popup_h;
  bmi.bmiHeader.biPlanes = 1;
  bmi.bmiHeader.biBitCount = 32;
  bmi.bmiHeader.biCompression = BI_RGB;
  SetDIBitsToDevice(w->popup_hdc, 0, 0, (DWORD)w->popup_w, (DWORD)w->popup_h, 0, 0, 0,
                    (UINT)w->popup_h, px, &bmi, DIB_RGB_COLORS);
}
void win32_set_window_icon(Win32Backend *w, int width, int height, const uint8_t *rgba) {
  if (!w || !w->hwnd || !rgba || width <= 0 || height <= 0 || width > 256 || height > 256)
    return;
  BITMAPV5HEADER bi;
  memset(&bi, 0, sizeof(bi));
  bi.bV5Size = sizeof(bi);
  bi.bV5Width = width;
  bi.bV5Height = -height; /* top-down DIB */
  bi.bV5Planes = 1;
  bi.bV5BitCount = 32;
  bi.bV5Compression = BI_BITFIELDS;
  bi.bV5RedMask = 0x00FF0000u;
  bi.bV5GreenMask = 0x0000FF00u;
  bi.bV5BlueMask = 0x000000FFu;
  bi.bV5AlphaMask = 0xFF000000u;

  void *bits = NULL;
  HBITMAP color_bmp =
      CreateDIBSection(w->hdc, (const BITMAPINFO *)&bi, DIB_RGB_COLORS, &bits, NULL, 0);
  if (!color_bmp || !bits) {
    if (color_bmp)
      DeleteObject(color_bmp);
    return;
  }
  uint8_t *dst = (uint8_t *)bits;
  for (int i = 0; i < width * height; i++) {
    dst[i * 4 + 0] = rgba[i * 4 + 2]; /* B */
    dst[i * 4 + 1] = rgba[i * 4 + 1]; /* G */
    dst[i * 4 + 2] = rgba[i * 4 + 0]; /* R */
    dst[i * 4 + 3] = rgba[i * 4 + 3]; /* A */
  }
  HBITMAP mask_bmp = CreateBitmap(width, height, 1, 1, NULL);
  ICONINFO ii;
  memset(&ii, 0, sizeof(ii));
  ii.fIcon = TRUE;
  ii.hbmMask = mask_bmp;
  ii.hbmColor = color_bmp;
  HICON icon = CreateIconIndirect(&ii);
  if (mask_bmp)
    DeleteObject(mask_bmp);
  DeleteObject(color_bmp);
  if (!icon)
    return;

  if (w->app_icon)
    DestroyIcon(w->app_icon);
  w->app_icon = icon;
  SendMessageW(w->hwnd, WM_SETICON, ICON_BIG, (LPARAM)icon);
  SendMessageW(w->hwnd, WM_SETICON, ICON_SMALL, (LPARAM)icon);
}

void win32_set_window_title(Win32Backend *w, const char *title) {
  if (!w || !w->hwnd || !title || !title[0])
    return;
  wchar_t wtitle[256];
  if (MultiByteToWideChar(CP_UTF8, 0, title, -1, wtitle, 256) > 0) {
    SetWindowTextW(w->hwnd, wtitle);
  }
}

void win32_set_min_size(Win32Backend *w, int min_w, int min_h) {
  if (!w)
    return;
  w->min_w = min_w > 0 ? min_w : 0;
  w->min_h = min_h > 0 ? min_h : 0;
}

void win32_set_max_size(Win32Backend *w, int max_w, int max_h) {
  if (!w)
    return;
  w->max_w = max_w > 0 ? max_w : 0;
  w->max_h = max_h > 0 ? max_h : 0;
}

void win32_set_resizable(Win32Backend *w, int resizable) {
  if (!w)
    return;
  w->resizable = resizable ? 1 : 0;
  if (!w->hwnd)
    return;
  LONG_PTR style = GetWindowLongPtrW(w->hwnd, GWL_STYLE);
  if (w->resizable) {
    style |= (LONG_PTR)(WS_THICKFRAME | WS_MAXIMIZEBOX);
  } else {
    style &= ~(LONG_PTR)(WS_THICKFRAME | WS_MAXIMIZEBOX);
  }
  SetWindowLongPtrW(w->hwnd, GWL_STYLE, style);
  SetWindowPos(w->hwnd, NULL, 0, 0, 0, 0,
               SWP_NOMOVE | SWP_NOSIZE | SWP_NOZORDER | SWP_FRAMECHANGED);
}
#endif /* _WIN32 */
