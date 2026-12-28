//go:build linux && !android

#if defined(__linux__) && !defined(__ANDROID__)
#define _GNU_SOURCE
#include "csrc/wayland/wl_abi.h"
#include "csrc/wayland/wl_clipboard.c"
#include "csrc/wayland/wl_egl.c"
#include "csrc/wayland/wl_loader.c"
#include "csrc/wayland/wl_window.c"
#endif
