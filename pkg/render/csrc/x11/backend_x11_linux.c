#if defined(__linux__) && !defined(__ANDROID__)
#define _GNU_SOURCE
#include "../common/ui_common.h"

#include <dlfcn.h>
#include <errno.h>
#include <poll.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/ipc.h>
#include <sys/shm.h>
#include <time.h>

static inline double x11_now_ms(void) {
  struct timespec ts;
  clock_gettime(CLOCK_MONOTONIC, &ts);
  return (double)ts.tv_sec * 1000.0 + (double)ts.tv_nsec * 1e-6;
}

typedef unsigned long XID;
typedef unsigned long Atom;
typedef void *Display;
typedef void *Visual;
typedef void *GC;
typedef int Bool;

typedef struct {
  int width, height;
  int xoffset;
  int format;
  char *data;
  int byte_order;
  int bitmap_unit;
  int bitmap_bit_order;
  int bitmap_pad;
  int depth;
  int bytes_per_line;
  int bits_per_pixel;
  unsigned long red_mask, green_mask, blue_mask;
  char *obdata;
  void *funcs[12];
} XImageLite;

typedef struct {
  unsigned long shmseg;
  int shmid;
  char *shmaddr;
  Bool readOnly;
} XShmSegmentInfoLite;

/* Standard Xlib event structs (64-bit Linux LP64 ABI) */
typedef struct {
  int type;
  unsigned long serial;
  Bool send_event;
  Display *display;
  XID window;
  XID root;
  XID subwindow;
  unsigned long time;
  int x, y;
  int x_root, y_root;
  unsigned int state;
  unsigned int button_or_keycode;
  Bool same_screen;
} XInputEvtLite;

typedef struct {
  int type;
  unsigned long serial;
  Bool send_event;
  Display *display;
  XID event;
  XID window;
  int x, y;
  int width, height;
} XConfigureEvtLite;

typedef struct {
  int type;
  unsigned long serial;
  Bool send_event;
  Display *display;
  XID window;
  Atom message_type;
  int format;
  union {
    char b[20];
    short s[10];
    long l[5];
  } data;
} XClientMsgEvtLite;

typedef struct {
  int type;
  unsigned long serial;
  Bool send_event;
  Display *display;
  XID requestor;
  Atom selection;
  Atom target;
  Atom property;
  unsigned long time;
} XSelectionEvtLite;

typedef union {
  int type;
  XInputEvtLite input;
  XConfigureEvtLite config;
  XClientMsgEvtLite client;
  XSelectionEvtLite selection;
  long pad[24];
} XEventLite;

#define X_KeyPress 2
#define X_ButtonPress 4
#define X_ButtonRelease 5
#define X_MotionNotify 6
#define X_Expose 12
#define X_ConfigureNotify 22
#define X_SelectionNotify 31
#define X_ClientMessage 33
#define X_ZPixmap 2

#define X_ATOM_ATOM 4
#define X_ATOM_WM_NORMAL_HINTS 40
#define X_ATOM_WM_SIZE_HINTS 41
#define X_PMinSize (1L << 4)
#define X_PMaxSize (1L << 5)
#define X_PROP_REPLACE 0

#define X_KeyPressMask (1L << 0)
#define X_ButtonPressMask (1L << 2)
#define X_ButtonReleaseMask (1L << 3)
#define X_PointerMotionMask (1L << 6)
#define X_ExposureMask (1L << 15)
#define X_StructureNotifyMask (1L << 17)

typedef struct X11Backend {
  void *x11_lib;
  void *xext_lib;
  Display *dpy;
  int screen;
  XID win;
  GC gc;
  Atom wm_delete;
  Visual *visual;
  int depth;
  int width, height;
  int min_w, min_h;
  int max_w, max_h;
  int resizable;
  int use_shm;
  int should_close;
  int mouse_x, mouse_y, mouse_down, clicked, right_clicked, scroll_y, key_pressed, mods;
  int first_frame;
  char detail[160];

  /* X11 XDND v5 state. */
  Atom xdnd_aware;
  Atom xdnd_enter;
  Atom xdnd_position;
  Atom xdnd_status;
  Atom xdnd_leave;
  Atom xdnd_drop;
  Atom xdnd_finished;
  Atom xdnd_selection;
  Atom xdnd_action_copy;
  Atom xdnd_type_list;
  Atom atom_uri_list;
  Atom atom_utf8_str;
  Atom atom_xdnd_prop;
  XID dnd_src_win;
  Atom dnd_target_type;
  int dnd_active;
  int dnd_x, dnd_y;
  int dnd_dropped;
  char dnd_data[8192];
  int dnd_len;

  CpuRenderer *cpu;
  XImageLite *img;
  XShmSegmentInfoLite shm_info;

  Display *(*XOpenDisplay)(const char *);
  int (*XCloseDisplay)(Display *);
  int (*XDefaultScreen)(Display *);
  XID (*XRootWindow)(Display *, int);
  Visual *(*XDefaultVisual)(Display *, int);
  int (*XDefaultDepth)(Display *, int);
  XID (*XCreateSimpleWindow)(Display *, XID, int, int, unsigned int, unsigned int, unsigned int,
                             unsigned long, unsigned long);
  int (*XStoreName)(Display *, XID, const char *);
  Atom (*XInternAtom)(Display *, const char *, Bool);
  int (*XChangeProperty)(Display *, XID, Atom, Atom, int, int, const unsigned char *, int);
  int (*XGetWindowProperty)(Display *, XID, Atom, long, long, Bool, Atom, Atom *, int *,
                            unsigned long *, unsigned long *, unsigned char **);
  int (*XFree)(void *);
  int (*XSendEvent)(Display *, XID, Bool, long, XEventLite *);
  int (*XConvertSelection)(Display *, Atom, Atom, Atom, XID, unsigned long);
  Bool (*XTranslateCoordinates)(Display *, XID, XID, int, int, int *, int *, XID *);
  int (*XSetWMProtocols)(Display *, XID, Atom *, int);
  int (*XSelectInput)(Display *, XID, long);
  int (*XMapWindow)(Display *, XID);
  GC (*XCreateGC)(Display *, XID, unsigned long, void *);
  int (*XFreeGC)(Display *, GC);
  int (*XDestroyWindow)(Display *, XID);
  int (*XPending)(Display *);
  int (*XNextEvent)(Display *, XEventLite *);
  int (*XConnectionNumber)(Display *);
  int (*XFlush)(Display *);
  int (*XSync)(Display *, Bool);
  XImageLite *(*XCreateImage)(Display *, Visual *, unsigned int, int, int, char *, unsigned int,
                              unsigned int, int, int);
  int (*XPutImage)(Display *, XID, GC, XImageLite *, int, int, int, int, unsigned int,
                   unsigned int);

  Bool (*XShmQueryExtension)(Display *);
  XImageLite *(*XShmCreateImage)(Display *, Visual *, unsigned int, int, char *,
                                 XShmSegmentInfoLite *, unsigned int, unsigned int);
  int (*XShmAttach)(Display *, XShmSegmentInfoLite *);
  int (*XShmDetach)(Display *, XShmSegmentInfoLite *);
  int (*XShmPutImage)(Display *, XID, GC, XImageLite *, int, int, int, int, unsigned int,
                      unsigned int, Bool);
} X11Backend;

static void destroy_ximage(X11Backend *x) {
  if (!x->img)
    return;
  if (x->use_shm) {
    if (x->XShmDetach)
      x->XShmDetach(x->dpy, &x->shm_info);
    if (x->XSync)
      x->XSync(x->dpy, 0);
    if (x->shm_info.shmaddr && x->shm_info.shmaddr != (char *)-1)
      shmdt(x->shm_info.shmaddr);
    if (x->shm_info.shmid >= 0)
      shmctl(x->shm_info.shmid, IPC_RMID, NULL);
    x->shm_info.shmid = -1;
    x->shm_info.shmaddr = NULL;
  }
  /* Free XImage struct via XDestroyImage function pointer or free */
  x->img->data = NULL;
  free(x->img);
  x->img = NULL;
}

static void x11_apply_size_hints(X11Backend *x) {
  if (!x || !x->dpy || !x->win || !x->XChangeProperty)
    return;
  int mw = x->min_w;
  int mh = x->min_h;
  int xw = x->max_w;
  int xh = x->max_h;
  if (!x->resizable) {
    mw = xw = x->width > 0 ? x->width : 1;
    mh = xh = x->height > 0 ? x->height : 1;
  }
  /* LP64 Xlib format=32 expects long[18] for XSizeHints:
     flags at [0], min_w/min_h at [5]/[6], max_w/max_h at [7]/[8]. */
  long hints[18];
  memset(hints, 0, sizeof(hints));
  if (mw > 0 || mh > 0) {
    hints[0] |= X_PMinSize;
    hints[5] = (long)(mw > 0 ? mw : 1);
    hints[6] = (long)(mh > 0 ? mh : 1);
  }
  if (xw > 0 || xh > 0) {
    hints[0] |= X_PMaxSize;
    hints[7] = (long)(xw > 0 ? xw : 32767);
    hints[8] = (long)(xh > 0 ? xh : 32767);
  }
  x->XChangeProperty(x->dpy, x->win, (Atom)X_ATOM_WM_NORMAL_HINTS, (Atom)X_ATOM_WM_SIZE_HINTS, 32,
                     X_PROP_REPLACE, (const unsigned char *)hints, 18);

  if (x->XInternAtom) {
    Atom mwm = x->XInternAtom(x->dpy, "_MOTIF_WM_HINTS", 0);
    if (mwm) {
      /* flags = 1 (MWM_HINTS_FUNCTIONS); leave decorations bit unset. */
      unsigned long mwm_hints[5] = {
          1UL, x->resizable ? 1UL /* MWM_FUNC_ALL */ : (4UL | 8UL | 32UL) /* MOVE|MIN|CLOSE */,
          0UL, 0UL,
          0UL,
      };
      x->XChangeProperty(x->dpy, x->win, mwm, mwm, 32, X_PROP_REPLACE,
                         (const unsigned char *)mwm_hints, 5);
    }
  }
  if (x->XFlush)
    x->XFlush(x->dpy);
}

void x11_set_min_size(X11Backend *x, int min_w, int min_h) {
  if (!x)
    return;
  if (min_w > 0)
    x->min_w = min_w;
  if (min_h > 0)
    x->min_h = min_h;
  x11_apply_size_hints(x);
}

void x11_set_max_size(X11Backend *x, int max_w, int max_h) {
  if (!x)
    return;
  x->max_w = max_w > 0 ? max_w : 0;
  x->max_h = max_h > 0 ? max_h : 0;
  x11_apply_size_hints(x);
}

void x11_set_resizable(X11Backend *x, int resizable) {
  if (!x)
    return;
  x->resizable = resizable ? 1 : 0;
  x11_apply_size_hints(x);
}

static int create_ximage(X11Backend *x) {
  destroy_ximage(x);
  int stride_px = 0;
  uint32_t *pixels = cpu_renderer_pixels(x->cpu, &stride_px);

  if (x->use_shm && x->XShmCreateImage) {
    memset(&x->shm_info, 0, sizeof(x->shm_info));
    x->shm_info.shmid = -1;
    x->img = x->XShmCreateImage(x->dpy, x->visual, (unsigned int)x->depth, X_ZPixmap, NULL,
                                &x->shm_info, (unsigned int)stride_px, (unsigned int)x->height);
    if (x->img) {
      size_t sz = (size_t)x->img->bytes_per_line * (size_t)x->img->height;
      x->shm_info.shmid = shmget(IPC_PRIVATE, sz, IPC_CREAT | 0600);
      if (x->shm_info.shmid >= 0) {
        x->shm_info.shmaddr = (char *)shmat(x->shm_info.shmid, NULL, 0);
        if (x->shm_info.shmaddr != (char *)-1) {
          x->img->data = x->shm_info.shmaddr;
          x->shm_info.readOnly = 0;
          if (x->XShmAttach(x->dpy, &x->shm_info)) {
            x->XSync(x->dpy, 0);
            shmctl(x->shm_info.shmid, IPC_RMID, NULL);
            x->shm_info.shmid = -1;
            x->first_frame = 1;
            return 0;
          }
          shmdt(x->shm_info.shmaddr);
        }
        shmctl(x->shm_info.shmid, IPC_RMID, NULL);
      }
      free(x->img);
      x->img = NULL;
    }
    x->use_shm = 0;
  }

  x->img = x->XCreateImage(x->dpy, x->visual, (unsigned int)x->depth, X_ZPixmap, 0, (char *)pixels,
                           (unsigned int)stride_px, (unsigned int)x->height, 32, stride_px * 4);
  x->first_frame = 1;
  return x->img ? 0 : -1;
}

X11Backend *x11_backend_open(int width, int height, const char *title, int threads, int resizable,
                             char *err, int err_len) {
  X11Backend *x = (X11Backend *)calloc(1, sizeof(X11Backend));
  if (!x)
    return NULL;
  x->width = width;
  x->height = height;
  x->resizable = resizable ? 1 : 0;
  x->min_w = width < 320 ? width : 320;
  x->min_h = height < 240 ? height : 240;
  x->max_w = 0;
  x->max_h = 0;
  x->shm_info.shmid = -1;

  x->x11_lib = dlopen("libX11.so.6", RTLD_LAZY | RTLD_LOCAL);
  if (!x->x11_lib) {
    snprintf(err, (size_t)err_len, "libX11.so.6 not found");
    free(x);
    return NULL;
  }

  x->XOpenDisplay = dlsym(x->x11_lib, "XOpenDisplay");
  x->XCloseDisplay = dlsym(x->x11_lib, "XCloseDisplay");
  x->XDefaultScreen = dlsym(x->x11_lib, "XDefaultScreen");
  x->XRootWindow = dlsym(x->x11_lib, "XRootWindow");
  x->XDefaultVisual = dlsym(x->x11_lib, "XDefaultVisual");
  x->XDefaultDepth = dlsym(x->x11_lib, "XDefaultDepth");
  x->XCreateSimpleWindow = dlsym(x->x11_lib, "XCreateSimpleWindow");
  x->XStoreName = dlsym(x->x11_lib, "XStoreName");
  x->XInternAtom = dlsym(x->x11_lib, "XInternAtom");
  x->XChangeProperty = dlsym(x->x11_lib, "XChangeProperty");
  x->XGetWindowProperty = dlsym(x->x11_lib, "XGetWindowProperty");
  x->XFree = dlsym(x->x11_lib, "XFree");
  x->XSendEvent = dlsym(x->x11_lib, "XSendEvent");
  x->XConvertSelection = dlsym(x->x11_lib, "XConvertSelection");
  x->XTranslateCoordinates = dlsym(x->x11_lib, "XTranslateCoordinates");
  x->XSetWMProtocols = dlsym(x->x11_lib, "XSetWMProtocols");
  x->XSelectInput = dlsym(x->x11_lib, "XSelectInput");
  x->XMapWindow = dlsym(x->x11_lib, "XMapWindow");
  x->XCreateGC = dlsym(x->x11_lib, "XCreateGC");
  x->XFreeGC = dlsym(x->x11_lib, "XFreeGC");
  x->XDestroyWindow = dlsym(x->x11_lib, "XDestroyWindow");
  x->XPending = dlsym(x->x11_lib, "XPending");
  x->XNextEvent = dlsym(x->x11_lib, "XNextEvent");
  x->XConnectionNumber = dlsym(x->x11_lib, "XConnectionNumber");
  x->XFlush = dlsym(x->x11_lib, "XFlush");
  x->XSync = dlsym(x->x11_lib, "XSync");
  x->XCreateImage = dlsym(x->x11_lib, "XCreateImage");
  x->XPutImage = dlsym(x->x11_lib, "XPutImage");

  x->dpy = x->XOpenDisplay(NULL);
  if (!x->dpy) {
    snprintf(err, (size_t)err_len,
             "X11 display unavailable (DISPLAY not set or X server unreachable)");
    dlclose(x->x11_lib);
    free(x);
    return NULL;
  }

  x->xext_lib = dlopen("libXext.so.6", RTLD_LAZY | RTLD_LOCAL);
  if (x->xext_lib) {
    x->XShmQueryExtension = dlsym(x->xext_lib, "XShmQueryExtension");
    x->XShmCreateImage = dlsym(x->xext_lib, "XShmCreateImage");
    x->XShmAttach = dlsym(x->xext_lib, "XShmAttach");
    x->XShmDetach = dlsym(x->xext_lib, "XShmDetach");
    x->XShmPutImage = dlsym(x->xext_lib, "XShmPutImage");
    if (x->XShmQueryExtension && x->XShmQueryExtension(x->dpy)) {
      x->use_shm = 1;
    }
  }

  x->screen = x->XDefaultScreen(x->dpy);
  x->visual = x->XDefaultVisual(x->dpy, x->screen);
  x->depth = x->XDefaultDepth(x->dpy, x->screen);
  XID root = x->XRootWindow(x->dpy, x->screen);

  x->win = x->XCreateSimpleWindow(x->dpy, root, 0, 0, (unsigned int)width, (unsigned int)height, 0,
                                  0, 0x0F1117);
  x->XStoreName(x->dpy, x->win, title);
  x->wm_delete = x->XInternAtom(x->dpy, "WM_DELETE_WINDOW", 0);
  x->XSetWMProtocols(x->dpy, x->win, &x->wm_delete, 1);

  /* Advertise XDND v5 support */
  x->xdnd_aware = x->XInternAtom(x->dpy, "XdndAware", 0);
  x->xdnd_enter = x->XInternAtom(x->dpy, "XdndEnter", 0);
  x->xdnd_position = x->XInternAtom(x->dpy, "XdndPosition", 0);
  x->xdnd_status = x->XInternAtom(x->dpy, "XdndStatus", 0);
  x->xdnd_leave = x->XInternAtom(x->dpy, "XdndLeave", 0);
  x->xdnd_drop = x->XInternAtom(x->dpy, "XdndDrop", 0);
  x->xdnd_finished = x->XInternAtom(x->dpy, "XdndFinished", 0);
  x->xdnd_selection = x->XInternAtom(x->dpy, "XdndSelection", 0);
  x->xdnd_action_copy = x->XInternAtom(x->dpy, "XdndActionCopy", 0);
  x->xdnd_type_list = x->XInternAtom(x->dpy, "XdndTypeList", 0);
  x->atom_uri_list = x->XInternAtom(x->dpy, "text/uri-list", 0);
  x->atom_utf8_str = x->XInternAtom(x->dpy, "UTF8_STRING", 0);
  x->atom_xdnd_prop = x->XInternAtom(x->dpy, "TIVEN_XDND_PROP", 0);
  if (title && title[0] && x->XChangeProperty && x->atom_utf8_str) {
    Atom net_name = x->XInternAtom(x->dpy, "_NET_WM_NAME", 0);
    if (net_name) {
      x->XChangeProperty(x->dpy, x->win, net_name, x->atom_utf8_str, 8, X_PROP_REPLACE,
                         (const unsigned char *)title, (int)strlen(title));
    }
  }
  if (x->xdnd_aware && x->XChangeProperty) {
    unsigned long xdnd_ver = 5;
    x->XChangeProperty(x->dpy, x->win, x->xdnd_aware, X_ATOM_ATOM, 32, X_PROP_REPLACE,
                       (const unsigned char *)&xdnd_ver, 1);
  }

  x->XSelectInput(x->dpy, x->win,
                  X_ExposureMask | X_KeyPressMask | X_ButtonPressMask | X_ButtonReleaseMask |
                      X_PointerMotionMask | X_StructureNotifyMask);
  x->gc = x->XCreateGC(x->dpy, x->win, 0, NULL);
  x11_apply_size_hints(x);
  x->XMapWindow(x->dpy, x->win);
  x->XFlush(x->dpy);

  x->cpu = cpu_renderer_create(width, height, threads);
  if (!x->cpu || create_ximage(x) != 0) {
    snprintf(err, (size_t)err_len, "failed to create X11 image buffer");
    if (x->cpu)
      cpu_renderer_destroy(x->cpu);
    x->XCloseDisplay(x->dpy);
    if (x->xext_lib)
      dlclose(x->xext_lib);
    dlclose(x->x11_lib);
    free(x);
    return NULL;
  }

  snprintf(x->detail, sizeof(x->detail), "X11 %s (64x32 tiles, %dT SIMD)",
           x->use_shm ? "MIT-SHM" : "XPutImage", threads);
  return x;
}

void x11_backend_poll(X11Backend *x, UIInputState *out) {
  int resized = 0;
  int has_cfg = 0;
  int cfg_w = x->width;
  int cfg_h = x->height;

  while (x->XPending(x->dpy) > 0) {
    XEventLite ev;
    x->XNextEvent(x->dpy, &ev);
    if (ev.type == X_MotionNotify) {
      x->mouse_x = ev.input.x;
      x->mouse_y = ev.input.y;
    } else if (ev.type == X_ButtonPress && ev.input.button_or_keycode == 1) {
      x->mouse_down = 1;
    } else if (ev.type == X_ButtonPress && ev.input.button_or_keycode == 3) {
      x->right_clicked = 1;
    } else if (ev.type == X_ButtonPress && ev.input.button_or_keycode == 4) {
      x->scroll_y -= 44;
    } else if (ev.type == X_ButtonPress && ev.input.button_or_keycode == 5) {
      x->scroll_y += 44;
    } else if (ev.type == X_ButtonRelease && ev.input.button_or_keycode == 1) {
      if (x->mouse_down)
        x->clicked = 1;
      x->mouse_down = 0;
    } else if (ev.type == X_KeyPress) {
      unsigned int kc = ev.input.button_or_keycode;
      unsigned int st = ev.input.state;
      int mods = 0;
      if (st & 1)
        mods |= UI_MOD_SHIFT;
      if (st & 4)
        mods |= UI_MOD_CTRL;
      if (st & 8)
        mods |= UI_MOD_ALT;
      x->mods = mods;
      if (kc == 9) {
        x->key_pressed = UI_KEY_ESC;
      } else if (kc == 22) {
        x->key_pressed = UI_KEY_BACKSPACE;
      } else if (kc == 23) {
        x->key_pressed = UI_KEY_TAB;
      } else if (kc == 36) {
        x->key_pressed = UI_KEY_ENTER;
      } else if (kc == 111) {
        x->key_pressed = UI_KEY_UP;
      } else if (kc == 116) {
        x->key_pressed = UI_KEY_DOWN;
      } else if (kc == 113) {
        x->key_pressed = UI_KEY_LEFT;
      } else if (kc == 114) {
        x->key_pressed = UI_KEY_RIGHT;
      } else if (kc == 96) {
        x->key_pressed = UI_KEY_F12;
      } else if ((mods & UI_MOD_CTRL) && kc >= 8 && kc - 8 < 58) {
        static const unsigned char evdev_map[58] = {
            [2] = '1',  [3] = '2',  [4] = '3',  [5] = '4',  [6] = '5',  [7] = '6',
            [8] = '7',  [9] = '8',  [10] = '9', [11] = '0', [16] = 'Q', [17] = 'W',
            [18] = 'E', [19] = 'R', [20] = 'T', [21] = 'Y', [22] = 'U', [23] = 'I',
            [24] = 'O', [25] = 'P', [30] = 'A', [31] = 'S', [32] = 'D', [33] = 'F',
            [34] = 'G', [35] = 'H', [36] = 'J', [37] = 'K', [38] = 'L', [44] = 'Z',
            [45] = 'X', [46] = 'C', [47] = 'V', [48] = 'B', [49] = 'N', [50] = 'M',
        };
        if (evdev_map[kc - 8])
          x->key_pressed = (int)evdev_map[kc - 8];
      }
    } else if (ev.type == X_Expose) {
      x->first_frame = 1;
    } else if (ev.type == X_ConfigureNotify) {
      if (ev.config.width > 0 && ev.config.height > 0) {
        cfg_w = ev.config.width;
        cfg_h = ev.config.height;
        has_cfg = 1;
      }
    } else if (ev.type == X_ClientMessage) {
      Atom mt = ev.client.message_type;
      if ((Atom)ev.client.data.l[0] == x->wm_delete) {
        x->should_close = 1;
      } else if (mt == x->xdnd_enter) {
        x->dnd_src_win = (XID)ev.client.data.l[0];
        x->dnd_target_type = 0;
        x->dnd_active = 1;
        if ((ev.client.data.l[1] & 1) && x->XGetWindowProperty && x->XFree) {
          Atom actual_type = 0;
          int actual_fmt = 0;
          unsigned long nitems = 0, bytes_after = 0;
          unsigned char *data = NULL;
          if (x->XGetWindowProperty(x->dpy, x->dnd_src_win, x->xdnd_type_list, 0, 64, 0,
                                    X_ATOM_ATOM, &actual_type, &actual_fmt, &nitems, &bytes_after,
                                    &data) == 0 &&
              data) {
            Atom *atoms = (Atom *)data;
            for (unsigned long i = 0; i < nitems; i++) {
              if (atoms[i] == x->atom_uri_list) {
                x->dnd_target_type = x->atom_uri_list;
                break;
              }
              if (atoms[i] == x->atom_utf8_str && !x->dnd_target_type)
                x->dnd_target_type = x->atom_utf8_str;
            }
            x->XFree(data);
          }
        } else {
          for (int i = 2; i <= 4; i++) {
            Atom a = (Atom)ev.client.data.l[i];
            if (a == x->atom_uri_list) {
              x->dnd_target_type = x->atom_uri_list;
              break;
            }
            if (a == x->atom_utf8_str && !x->dnd_target_type)
              x->dnd_target_type = x->atom_utf8_str;
          }
        }
      } else if (mt == x->xdnd_position) {
        x->dnd_src_win = (XID)ev.client.data.l[0];
        int rx = (int)((ev.client.data.l[2] >> 16) & 0xFFFF);
        int ry = (int)(ev.client.data.l[2] & 0xFFFF);
        int lx = rx, ly = ry;
        if (x->XTranslateCoordinates) {
          XID child = 0;
          x->XTranslateCoordinates(x->dpy, x->XRootWindow(x->dpy, x->screen), x->win, rx, ry, &lx,
                                   &ly, &child);
        }
        x->dnd_x = lx;
        x->dnd_y = ly;
        x->dnd_active = 1;
        if (x->XSendEvent && x->dnd_src_win) {
          XEventLite reply;
          memset(&reply, 0, sizeof(reply));
          reply.client.type = X_ClientMessage;
          reply.client.window = x->dnd_src_win;
          reply.client.message_type = x->xdnd_status;
          reply.client.format = 32;
          reply.client.data.l[0] = (long)x->win;
          reply.client.data.l[1] = x->dnd_target_type ? 1 : 0;
          reply.client.data.l[4] = (long)x->xdnd_action_copy;
          x->XSendEvent(x->dpy, x->dnd_src_win, 0, 0, &reply);
          x->XFlush(x->dpy);
        }
      } else if (mt == x->xdnd_leave) {
        x->dnd_active = 0;
        x->dnd_src_win = 0;
        x->dnd_target_type = 0;
      } else if (mt == x->xdnd_drop) {
        x->dnd_src_win = (XID)ev.client.data.l[0];
        x->dnd_active = 0;
        unsigned long ts = (unsigned long)ev.client.data.l[2];
        if (x->dnd_target_type && x->XConvertSelection) {
          x->XConvertSelection(x->dpy, x->xdnd_selection, x->dnd_target_type, x->atom_xdnd_prop,
                               x->win, ts);
          x->XFlush(x->dpy);
        } else if (x->XSendEvent && x->dnd_src_win) {
          XEventLite fin;
          memset(&fin, 0, sizeof(fin));
          fin.client.type = X_ClientMessage;
          fin.client.window = x->dnd_src_win;
          fin.client.message_type = x->xdnd_finished;
          fin.client.format = 32;
          fin.client.data.l[0] = (long)x->win;
          x->XSendEvent(x->dpy, x->dnd_src_win, 0, 0, &fin);
          x->XFlush(x->dpy);
        }
      }
    } else if (ev.type == X_SelectionNotify) {
      if (ev.selection.selection == x->xdnd_selection &&
          ev.selection.property == x->atom_xdnd_prop && x->XGetWindowProperty && x->XFree) {
        Atom actual_type = 0;
        int actual_fmt = 0;
        unsigned long nitems = 0, bytes_after = 0;
        unsigned char *data = NULL;
        int accepted = 0;
        if (x->XGetWindowProperty(x->dpy, x->win, x->atom_xdnd_prop, 0, 2048, 1 /* delete */,
                                  0 /* AnyPropertyType */, &actual_type, &actual_fmt, &nitems,
                                  &bytes_after, &data) == 0 &&
            data) {
          if (actual_fmt == 8 && nitems > 0) {
            size_t cp = nitems;
            if (cp >= sizeof(x->dnd_data))
              cp = sizeof(x->dnd_data) - 1;
            memcpy(x->dnd_data, data, cp);
            x->dnd_data[cp] = '\0';
            x->dnd_len = (int)cp;
            x->dnd_dropped = 1;
            accepted = 1;
          }
          x->XFree(data);
        }
        if (x->XSendEvent && x->dnd_src_win) {
          XEventLite fin;
          memset(&fin, 0, sizeof(fin));
          fin.client.type = X_ClientMessage;
          fin.client.window = x->dnd_src_win;
          fin.client.message_type = x->xdnd_finished;
          fin.client.format = 32;
          fin.client.data.l[0] = (long)x->win;
          fin.client.data.l[1] = accepted ? 1 : 0;
          fin.client.data.l[2] = accepted ? (long)x->xdnd_action_copy : 0;
          x->XSendEvent(x->dpy, x->dnd_src_win, 0, 0, &fin);
          x->XFlush(x->dpy);
        }
        x->dnd_src_win = 0;
        x->dnd_target_type = 0;
      }
    }
  }

  if (has_cfg && (cfg_w != x->width || cfg_h != x->height)) {
    x->width = cfg_w;
    x->height = cfg_h;
    cpu_renderer_resize(x->cpu, x->width, x->height);
    cpu_renderer_invalidate(x->cpu);
    create_ximage(x);
    resized = 1;
  }

  out->mouse_x = x->mouse_x;
  out->mouse_y = x->mouse_y;
  out->mouse_down = x->mouse_down;
  out->clicked = x->clicked;
  out->right_clicked = x->right_clicked;
  out->scroll_y = x->scroll_y;
  out->width = x->width;
  out->height = x->height;
  out->resized = resized;
  out->should_close = x->should_close;
  x->should_close = 0;
  out->key_pressed = x->key_pressed;
  out->mods = x->mods;
  out->dnd_active = x->dnd_active;
  out->dnd_x = x->dnd_x;
  out->dnd_y = x->dnd_y;
  out->dnd_dropped = x->dnd_dropped;
  x->clicked = 0;
  x->right_clicked = 0;
  x->scroll_y = 0;
  x->key_pressed = 0;
}

int x11_dnd_take(X11Backend *x, char *out_buf, int out_cap) {
  if (!x || !out_buf || out_cap <= 1 || !x->dnd_dropped || x->dnd_len <= 0)
    return 0;
  int cp = x->dnd_len;
  if (cp >= out_cap)
    cp = out_cap - 1;
  memcpy(out_buf, x->dnd_data, (size_t)cp);
  out_buf[cp] = '\0';
  x->dnd_dropped = 0;
  x->dnd_len = 0;
  x->dnd_data[0] = '\0';
  return cp;
}

void x11_backend_wait(X11Backend *x, int timeout_ms) {
  if (!x || !x->dpy || timeout_ms <= 0)
    return;
  if (x->XPending && x->XPending(x->dpy) > 0)
    return;
  if (!x->XConnectionNumber)
    return;
  struct pollfd pfd = {.fd = x->XConnectionNumber(x->dpy), .events = POLLIN, .revents = 0};
  int ret;
  do {
    ret = poll(&pfd, 1, timeout_ms);
  } while (ret < 0 && errno == EINTR);
}

void x11_backend_render(X11Backend *x, const DrawCmd *cmds, int cmd_count, const uint8_t *text_buf,
                        int text_len, UIFrameStats *out_stats) {
  if (!x || !x->cpu || !x->img)
    return;
  cpu_renderer_render(x->cpu, cmds, cmd_count, text_buf, text_len, out_stats);
  double tp0 = x11_now_ms();
  if ((out_stats->dirty_w > 0 && out_stats->dirty_h > 0) || x->first_frame) {
    int stride_px = 0;
    uint32_t *src = cpu_renderer_pixels(x->cpu, &stride_px);
    int dx = x->first_frame ? 0 : out_stats->dirty_x;
    int dy = x->first_frame ? 0 : out_stats->dirty_y;
    int dw = x->first_frame ? x->width : out_stats->dirty_w;
    int dh = x->first_frame ? x->height : out_stats->dirty_h;
    if (dw <= 0 || dh <= 0) {
      dx = 0;
      dy = 0;
      dw = x->width;
      dh = x->height;
    }

    if (x->use_shm) {
      int bpl = x->img->bytes_per_line;
      for (int row = dy; row < dy + dh; row++) {
        memcpy(x->shm_info.shmaddr + (size_t)row * (size_t)bpl + (size_t)dx * 4,
               src + (size_t)row * (size_t)stride_px + (size_t)dx, (size_t)dw * 4);
      }
      x->XShmPutImage(x->dpy, x->win, x->gc, x->img, dx, dy, dx, dy, (unsigned int)dw,
                      (unsigned int)dh, 0);
    } else {
      x->img->data = (char *)src;
      x->XPutImage(x->dpy, x->win, x->gc, x->img, dx, dy, dx, dy, (unsigned int)dw,
                   (unsigned int)dh);
    }
    x->XFlush(x->dpy);
    x->first_frame = 0;
  }
  out_stats->present_ms = x11_now_ms() - tp0;
}

void x11_backend_close(X11Backend *x) {
  if (!x)
    return;
  destroy_ximage(x);
  cpu_renderer_destroy(x->cpu);
  if (x->gc)
    x->XFreeGC(x->dpy, x->gc);
  if (x->win)
    x->XDestroyWindow(x->dpy, x->win);
  if (x->dpy)
    x->XCloseDisplay(x->dpy);
  if (x->xext_lib)
    dlclose(x->xext_lib);
  if (x->x11_lib)
    dlclose(x->x11_lib);
  free(x);
}

const char *x11_backend_detail(X11Backend *x) { return x ? x->detail : ""; }
int x11_backend_save_ppm(X11Backend *x, const char *path) {
  return (x && x->cpu) ? cpu_renderer_save_ppm(x->cpu, path) : -1;
}

void x11_set_window_icon(X11Backend *x, int w, int h, const uint8_t *rgba) {
  if (!x || !x->dpy || !x->win || !x->XChangeProperty || !x->XInternAtom || !rgba || w <= 0 ||
      h <= 0)
    return;
  if (w > 256 || h > 256)
    return;
  size_t n = 2 + (size_t)w * (size_t)h;
  unsigned long *prop = (unsigned long *)malloc(n * sizeof(unsigned long));
  if (!prop)
    return;
  prop[0] = (unsigned long)w;
  prop[1] = (unsigned long)h;
  for (int i = 0; i < w * h; i++) {
    uint32_t r = rgba[i * 4 + 0];
    uint32_t g = rgba[i * 4 + 1];
    uint32_t b = rgba[i * 4 + 2];
    uint32_t a = rgba[i * 4 + 3];
    prop[2 + i] = (unsigned long)((a << 24) | (r << 16) | (g << 8) | b);
  }
  Atom net_icon = x->XInternAtom(x->dpy, "_NET_WM_ICON", 0);
  Atom cardinal = x->XInternAtom(x->dpy, "CARDINAL", 0);
  if (net_icon && cardinal) {
    x->XChangeProperty(x->dpy, x->win, net_icon, cardinal, 32, 0 /* PropModeReplace */,
                       (const unsigned char *)prop, (int)n);
    if (x->XFlush)
      x->XFlush(x->dpy);
  }
  free(prop);
}

void x11_set_window_title(X11Backend *x, const char *title) {
  if (!x || !x->dpy || !x->win || !title || !title[0])
    return;
  if (x->XStoreName) {
    x->XStoreName(x->dpy, x->win, title);
  }
  if (x->XChangeProperty && x->XInternAtom) {
    Atom net_name = x->XInternAtom(x->dpy, "_NET_WM_NAME", 0);
    Atom utf8_str = x->atom_utf8_str ? x->atom_utf8_str : x->XInternAtom(x->dpy, "UTF8_STRING", 0);
    if (net_name && utf8_str) {
      x->XChangeProperty(x->dpy, x->win, net_name, utf8_str, 8, X_PROP_REPLACE,
                         (const unsigned char *)title, (int)strlen(title));
    }
  }
  if (x->XFlush)
    x->XFlush(x->dpy);
}

#endif /* __linux__ && !__ANDROID__ */
