/* macOS Cocoa backend skeleton (NSWindow and CGImage). */
#ifdef __APPLE__
#import <Cocoa/Cocoa.h>
#import <CoreGraphics/CoreGraphics.h>
#include <ctype.h>
#include <float.h>
#include "../common/ui_common.h"

typedef struct CocoaBackend {
  NSWindow *window;
  NSView *view;
  CpuRenderer *cpu;
  int width, height;
  int resizable;
  float scale;
  int mouse_x, mouse_y, mouse_down, clicked, right_clicked, scroll_y;
  int key_pressed, mods, text_len, should_close, resized;
  char text_utf8[32];
  char detail[128];
} CocoaBackend;

CocoaBackend *cocoa_backend_open(int width, int height, const char *title, int threads,
                                 int resizable, char *err, int err_len) {
  @autoreleasepool {
    [NSApplication sharedApplication];
    [NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
    NSRect rect = NSMakeRect(100, 100, width, height);
    NSWindowStyleMask mask =
        NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable;
    if (resizable) {
      mask |= NSWindowStyleMaskResizable;
    }
    NSWindow *win = [[NSWindow alloc] initWithContentRect:rect
                                                styleMask:mask
                                                  backing:NSBackingStoreBuffered
                                                    defer:NO];
    if (!win) {
      snprintf(err, (size_t)err_len, "NSWindow creation failed");
      return NULL;
    }
    [win setTitle:[NSString stringWithUTF8String:(title ? title : "tiven")]];
    [win makeKeyAndOrderFront:nil];
    [NSApp activateIgnoringOtherApps:YES];

    CocoaBackend *c = (CocoaBackend *)calloc(1, sizeof(CocoaBackend));
    c->window = win;
    c->view = [win contentView];
    c->width = width;
    c->height = height;
    c->resizable = resizable ? 1 : 0;
    c->scale = (float)[win backingScaleFactor];
    if (c->scale < 1.0f)
      c->scale = 1.0f;
    c->cpu = cpu_renderer_create((int)(width * c->scale), (int)(height * c->scale), threads);
    snprintf(c->detail, sizeof(c->detail),
             "macOS Cocoa CGImage (64x32 tiles, %dT SIMD, %.1fx Retina)", threads, c->scale);
    return c;
  }
}

void cocoa_backend_poll(CocoaBackend *c, UIInputState *out) {
  @autoreleasepool {
    NSEvent *ev;
    while ((ev = [NSApp nextEventMatchingMask:NSEventMaskAny
                                    untilDate:nil
                                       inMode:NSDefaultRunLoopMode
                                      dequeue:YES])) {
      NSEventType t = [ev type];
      if (t == NSEventTypeMouseMoved || t == NSEventTypeLeftMouseDragged) {
        NSPoint p = [ev locationInWindow];
        c->mouse_x = (int)p.x;
        c->mouse_y = c->height - (int)p.y;
      } else if (t == NSEventTypeLeftMouseDown) {
        c->mouse_down = 1;
      } else if (t == NSEventTypeLeftMouseUp) {
        if (c->mouse_down)
          c->clicked = 1;
        c->mouse_down = 0;
      } else if (t == NSEventTypeRightMouseUp) {
        c->right_clicked = 1;
      } else if (t == NSEventTypeScrollWheel) {
        c->scroll_y += (int)[ev scrollingDeltaY];
      } else if (t == NSEventTypeKeyDown) {
        NSEventModifierFlags flags = [ev modifierFlags];
        int mods = 0;
        if (flags & NSEventModifierFlagShift)
          mods |= UI_MOD_SHIFT;
        if (flags & NSEventModifierFlagControl)
          mods |= UI_MOD_CTRL;
        if (flags & NSEventModifierFlagOption)
          mods |= UI_MOD_ALT;
        if (flags & NSEventModifierFlagCommand)
          mods |= UI_MOD_SUPER;
        c->mods = mods;

        unsigned short kc = [ev keyCode];
        if (kc == 53)
          c->key_pressed = 27; /* Esc */
        else if (kc == 36)
          c->key_pressed = 13; /* Enter */
        else if (kc == 51)
          c->key_pressed = 8; /* Backspace */
        else if (kc == 48)
          c->key_pressed = 9; /* Tab */
        else if (kc == 126)
          c->key_pressed = 1001; /* Up */
        else if (kc == 125)
          c->key_pressed = 1002; /* Down */
        else if (kc == 123)
          c->key_pressed = 1003; /* Left */
        else if (kc == 124)
          c->key_pressed = 1004; /* Right */
        if (mods & (UI_MOD_CTRL | UI_MOD_SUPER)) {
          if (c->key_pressed == 0) {
            NSString *ign = [ev charactersIgnoringModifiers];
            if (ign && [ign length] == 1) {
              unichar uch = [ign characterAtIndex:0];
              if (uch >= 0x20 && uch < 0x7F) {
                c->key_pressed = tolower((unsigned char)uch);
              }
            }
          }
        } else {
          NSString *chars = [ev characters];
          if (chars && [chars length] > 0) {
            const char *utf8 = [chars UTF8String];
            if (utf8 && (unsigned char)utf8[0] >= 0x20 && utf8[0] != 0x7F) {
              size_t n = strlen(utf8);
              if (n > sizeof(c->text_utf8))
                n = sizeof(c->text_utf8);
              memcpy(c->text_utf8, utf8, n);
              c->text_len = (int)n;
            }
          }
        }
      }
      [NSApp sendEvent:ev];
    }
    if (c->view) {
      NSRect bounds = [c->view bounds];
      int nw = (int)bounds.size.width;
      int nh = (int)bounds.size.height;
      float nsc = (float)[c->window backingScaleFactor];
      if (nsc < 1.0f)
        nsc = 1.0f;
      if (nw > 0 && nh > 0 && (nw != c->width || nh != c->height || nsc != c->scale)) {
        c->width = nw;
        c->height = nh;
        c->scale = nsc;
        c->resized = 1;
        cpu_renderer_resize(c->cpu, (int)(nw * nsc), (int)(nh * nsc));
      }
    }
    if (![c->window isVisible])
      c->should_close = 1;
    out->mouse_x = c->mouse_x;
    out->mouse_y = c->mouse_y;
    out->mouse_down = c->mouse_down;
    out->clicked = c->clicked;
    out->right_clicked = c->right_clicked;
    out->scroll_y = c->scroll_y;
    out->key_pressed = c->key_pressed;
    out->mods = c->mods;
    out->text_len = c->text_len;
    if (c->text_len > 0)
      memcpy(out->text_utf8, c->text_utf8, (size_t)c->text_len);
    out->width = c->width;
    out->height = c->height;
    out->scale = c->scale;
    out->resized = c->resized;
    out->should_close = c->should_close;
    c->clicked = c->right_clicked = c->scroll_y = c->key_pressed = c->text_len = c->resized = 0;
  }
}

void cocoa_backend_render(CocoaBackend *c, const DrawCmd *cmds, int cmd_count,
                          const uint8_t *text_buf, int text_len, UIFrameStats *out_stats) {
  cpu_renderer_render(c->cpu, cmds, cmd_count, text_buf, text_len, out_stats);
  int stride_px = 0;
  const uint32_t *px = cpu_renderer_pixels(c->cpu, &stride_px);
  if (!px || !c->view)
    return;
  int pw = (int)(c->width * c->scale), ph = (int)(c->height * c->scale);
  CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
  CGDataProviderRef prov =
      CGDataProviderCreateWithData(NULL, px, (size_t)stride_px * (size_t)ph * 4u, NULL);
  CGImageRef img = CGImageCreate((size_t)pw, (size_t)ph, 8, 32, (size_t)stride_px * 4u, cs,
                                 kCGBitmapByteOrder32Little | kCGImageAlphaNoneSkipFirst, prov,
                                 NULL, false, kCGRenderingIntentDefault);
  [c->view setWantsLayer:YES];
  [[c->view layer] setContents:(__bridge id)img];
  CGImageRelease(img);
  CGDataProviderRelease(prov);
  CGColorSpaceRelease(cs);
}

void cocoa_backend_close(CocoaBackend *c) {
  if (!c)
    return;
  if (c->cpu)
    cpu_renderer_destroy(c->cpu);
  if (c->window)
    [c->window close];
  free(c);
}

const char *cocoa_backend_detail(CocoaBackend *c) { return c ? c->detail : ""; }

int cocoa_backend_save_ppm(CocoaBackend *c, const char *path) {
  return (c && c->cpu) ? cpu_renderer_save_ppm(c->cpu, path) : -1;
}

void cocoa_set_window_icon(CocoaBackend *c, int width, int height, const uint8_t *rgba) {
  (void)c;
  if (!rgba || width <= 0 || height <= 0 || width > 256 || height > 256)
    return;
  @autoreleasepool {
    CGColorSpaceRef cs = CGColorSpaceCreateDeviceRGB();
    CGDataProviderRef prov =
        CGDataProviderCreateWithData(NULL, rgba, (size_t)width * (size_t)height * 4u, NULL);
    CGImageRef img = CGImageCreate((size_t)width, (size_t)height, 8, 32, (size_t)width * 4u, cs,
                                   kCGBitmapByteOrderDefault | kCGImageAlphaLast, prov, NULL, false,
                                   kCGRenderingIntentDefault);
    if (img) {
      NSImage *nsimg = [[NSImage alloc] initWithCGImage:img size:NSMakeSize(width, height)];
      [NSApp setApplicationIconImage:nsimg];
      CGImageRelease(img);
    }
    CGDataProviderRelease(prov);
    CGColorSpaceRelease(cs);
  }
}

void cocoa_set_window_title(CocoaBackend *c, const char *title) {
  if (!c || !c->window || !title || !title[0])
    return;
  @autoreleasepool {
    NSString *s = [NSString stringWithUTF8String:title];
    if (s)
      [c->window setTitle:s];
  }
}

void cocoa_set_min_size(CocoaBackend *c, int min_w, int min_h) {
  if (!c || !c->window)
    return;
  @autoreleasepool {
    CGFloat mw = min_w > 0 ? (CGFloat)min_w : 1.0;
    CGFloat mh = min_h > 0 ? (CGFloat)min_h : 1.0;
    NSRect frame = [c->window frameRectForContentRect:NSMakeRect(0, 0, mw, mh)];
    [c->window setMinSize:frame.size];
  }
}

void cocoa_set_max_size(CocoaBackend *c, int max_w, int max_h) {
  if (!c || !c->window)
    return;
  @autoreleasepool {
    if (max_w <= 0 && max_h <= 0) {
      [c->window setMaxSize:NSMakeSize(FLT_MAX, FLT_MAX)];
      return;
    }
    NSRect content = NSMakeRect(0, 0, 100, 100);
    NSRect frame = [c->window frameRectForContentRect:content];
    CGFloat dx = frame.size.width - content.size.width;
    CGFloat dy = frame.size.height - content.size.height;
    CGFloat xw = max_w > 0 ? (CGFloat)max_w + dx : (CGFloat)FLT_MAX;
    CGFloat xh = max_h > 0 ? (CGFloat)max_h + dy : (CGFloat)FLT_MAX;
    [c->window setMaxSize:NSMakeSize(xw, xh)];
  }
}

void cocoa_set_resizable(CocoaBackend *c, int resizable) {
  if (!c || !c->window)
    return;
  c->resizable = resizable ? 1 : 0;
  @autoreleasepool {
    NSWindowStyleMask mask = [c->window styleMask];
    if (c->resizable) {
      mask |= NSWindowStyleMaskResizable;
    } else {
      mask &= ~NSWindowStyleMaskResizable;
    }
    [c->window setStyleMask:mask];
  }
}
#endif /* __APPLE__ */
