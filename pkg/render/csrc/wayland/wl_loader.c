/* Wayland protocol listeners, registry binding, and lifecycle. */
static void on_xdg_wm_base_ping(void *data, struct wl_proxy *wm, uint32_t serial) {
  WaylandBackend *w = (WaylandBackend *)data;
  w->wl_proxy_marshal_flags(wm, 3, NULL, w->wl_proxy_get_version(wm), 0, serial);
}
static void (*xdg_wm_base_listener[])(void) = {(void (*)(void))on_xdg_wm_base_ping};

static void wl_recompute_output_scale(WaylandBackend *w) {
  if (!w || w->scale_override > 0.1f || w->has_frac_scale)
    return;
  int max_scale = 0;
  for (int i = 0; i < w->output_count; i++) {
    if (w->outputs[i].entered && w->outputs[i].scale > max_scale) {
      max_scale = w->outputs[i].scale;
    }
  }
  if (max_scale >= 1) {
    w->pending_scale = (float)max_scale;
    w->pending_scale120 = (uint32_t)(max_scale * 120);
  }
}

static void on_output_geometry(void *d, struct wl_proxy *o, int32_t x, int32_t y, int32_t pw,
                               int32_t ph, int32_t sp, const char *mk, const char *md, int32_t tr) {
  (void)d;
  (void)o;
  (void)x;
  (void)y;
  (void)pw;
  (void)ph;
  (void)sp;
  (void)mk;
  (void)md;
  (void)tr;
}
static void on_output_mode(void *d, struct wl_proxy *o, uint32_t fl, int32_t w, int32_t h,
                           int32_t rf) {
  (void)d;
  (void)o;
  (void)fl;
  (void)w;
  (void)h;
  (void)rf;
}
static void on_output_done(void *d, struct wl_proxy *o) {
  (void)d;
  (void)o;
}
static void on_output_scale(void *data, struct wl_proxy *out, int32_t factor) {
  WaylandBackend *w = (WaylandBackend *)data;
  if (factor < 1)
    factor = 1;
  for (int i = 0; i < w->output_count; i++) {
    if (w->outputs[i].proxy == out) {
      w->outputs[i].scale = factor;
      break;
    }
  }
  wl_recompute_output_scale(w);
}
static void (*output_listener[])(void) = {
    (void (*)(void))on_output_geometry,
    (void (*)(void))on_output_mode,
    (void (*)(void))on_output_done,
    (void (*)(void))on_output_scale,
};

static void on_surf_enter(void *data, struct wl_proxy *surf, struct wl_proxy *out) {
  (void)surf;
  WaylandBackend *w = (WaylandBackend *)data;
  for (int i = 0; i < w->output_count; i++) {
    if (w->outputs[i].proxy == out) {
      w->outputs[i].entered = 1;
      break;
    }
  }
  wl_recompute_output_scale(w);
}
static void on_surf_leave(void *data, struct wl_proxy *surf, struct wl_proxy *out) {
  (void)surf;
  WaylandBackend *w = (WaylandBackend *)data;
  for (int i = 0; i < w->output_count; i++) {
    if (w->outputs[i].proxy == out) {
      w->outputs[i].entered = 0;
      break;
    }
  }
  wl_recompute_output_scale(w);
}
static void on_surf_pref_scale(void *data, struct wl_proxy *surf, int32_t factor) {
  (void)surf;
  WaylandBackend *w = (WaylandBackend *)data;
  if (w->scale_override > 0.1f || w->has_frac_scale)
    return;
  if (factor >= 1 && factor <= 8) {
    w->pending_scale = (float)factor;
    w->pending_scale120 = (uint32_t)(factor * 120);
  }
}
static void on_surf_pref_transform(void *d, struct wl_proxy *surf, uint32_t tr) {
  (void)d;
  (void)surf;
  (void)tr;
}
static void (*surface_listener[])(void) = {
    (void (*)(void))on_surf_enter,
    (void (*)(void))on_surf_leave,
    (void (*)(void))on_surf_pref_scale,
    (void (*)(void))on_surf_pref_transform,
};

static void on_xdg_surface_configure(void *data, struct wl_proxy *surf, uint32_t serial) {
  WaylandBackend *w = (WaylandBackend *)data;
  /* Strict Wayland order: ack_configure -> set_window_geometry (logical DIPs) */
  w->wl_proxy_marshal_flags(surf, 4 /* ack_configure */, NULL, w->wl_proxy_get_version(surf), 0,
                            serial);
  int geom_w = 0, geom_h = 0;
  wl_state_on_surface_configure(&w->st, &geom_w, &geom_h);
  w->width = w->st.width;
  w->height = w->st.height;
  w->is_maximized = w->st.is_maximized;
  if (geom_w > 0 && geom_h > 0) {
    w->wl_proxy_marshal_flags(surf, 3 /* set_window_geometry */, NULL,
                              w->wl_proxy_get_version(surf), 0, (int32_t)0, (int32_t)0,
                              (int32_t)geom_w, (int32_t)geom_h);
  }
  w->configured = 1;
  if (w->width != w->buf_w || w->height != w->buf_h) {
    w->pending_resize = 1;
  }
}
static void (*xdg_surface_listener[])(void) = {(void (*)(void))on_xdg_surface_configure};

static void on_decor_configure(void *data, struct wl_proxy *dec, uint32_t mode) {
  (void)dec;
  WaylandBackend *w = (WaylandBackend *)data;
  wl_state_on_decor_configure(&w->st, mode);
  w->is_csd = w->st.is_csd;
}
static void (*decor_listener[])(void) = {(void (*)(void))on_decor_configure};

static void on_icon_mgr_size(void *data, struct wl_proxy *mgr, int32_t size) {
  (void)data;
  (void)mgr;
  (void)size;
}
static void on_icon_mgr_done(void *data, struct wl_proxy *mgr) {
  (void)data;
  (void)mgr;
}
static void (*icon_mgr_listener[])(void) = {
    (void (*)(void))on_icon_mgr_size,
    (void (*)(void))on_icon_mgr_done,
};

static void on_xdg_toplevel_configure(void *data, struct wl_proxy *top, int32_t width,
                                      int32_t height, struct wl_array *states) {
  (void)top;
  WaylandBackend *w = (WaylandBackend *)data;
  const uint32_t *st = NULL;
  size_t n = 0;
  if (states && states->data && states->size >= sizeof(uint32_t)) {
    st = (const uint32_t *)states->data;
    n = states->size / sizeof(uint32_t);
  }
  wl_state_on_toplevel_configure(&w->st, width, height, st, n);
}
static void on_xdg_toplevel_close(void *data, struct wl_proxy *top) {
  (void)top;
  ((WaylandBackend *)data)->should_close = 1;
}
static void (*xdg_toplevel_listener[])(void) = {
    (void (*)(void))on_xdg_toplevel_configure,
    (void (*)(void))on_xdg_toplevel_close,
};

static void on_ptr_enter(void *data, struct wl_proxy *p, uint32_t serial, struct wl_proxy *s,
                         int32_t sx, int32_t sy) {
  (void)p;
  WaylandBackend *w = (WaylandBackend *)data;
  w->last_serial = serial;
  w->ptr_enter_serial = serial;
  w->last_cursor = -1;
  if (w->popup_open && s && s == w->popup_surface) {
    w->popup_pointer_inside = 1;
    w->popup_mx = sx / 256;
    w->popup_my = sy / 256;
  } else {
    w->popup_pointer_inside = 0;
    w->mouse_x = sx / 256;
    w->mouse_y = sy / 256;
  }
}
static void on_ptr_leave(void *d, struct wl_proxy *p, uint32_t s, struct wl_proxy *su) {
  (void)p;
  (void)s;
  WaylandBackend *w = (WaylandBackend *)d;
  if (su && su == w->popup_surface) {
    w->popup_pointer_inside = 0;
  }
}
static void on_ptr_motion(void *data, struct wl_proxy *p, uint32_t time, int32_t sx, int32_t sy) {
  (void)p;
  (void)time;
  WaylandBackend *w = (WaylandBackend *)data;
  if (w->popup_open && w->popup_pointer_inside) {
    w->popup_mx = sx / 256;
    w->popup_my = sy / 256;
  } else {
    w->mouse_x = sx / 256;
    w->mouse_y = sy / 256;
  }
}
static void on_ptr_button(void *data, struct wl_proxy *p, uint32_t serial, uint32_t time,
                          uint32_t button, uint32_t state) {
  (void)p;
  (void)time;
  WaylandBackend *w = (WaylandBackend *)data;
  w->last_serial = serial;
  if (w->popup_open && w->popup_pointer_inside) {
    if (button == 272) {
      if (state == 1) {
        w->popup_down = 1;
      } else {
        if (w->popup_down)
          w->popup_clicked = 1;
        w->popup_down = 0;
      }
    }
    return;
  }
  if (button == 272) {
    if (state == 1) {
      w->mouse_down = 1;
    } else {
      if (w->mouse_down)
        w->clicked = 1;
      w->mouse_down = 0;
    }
  } else if (button == 273) {
    if (state == 1) {
      w->right_clicked = 1;
    }
  }
}
static void on_ptr_axis(void *data, struct wl_proxy *p, uint32_t t, uint32_t axis, int32_t value) {
  (void)p;
  (void)t;
  WaylandBackend *w = (WaylandBackend *)data;
  if (axis == 0 && value != 0) {
    int px = (value * 3) / 256;
    if (px == 0)
      px = (value > 0) ? 16 : -16;
    w->scroll_y += px;
  }
}
static void on_ptr_frame(void *d, struct wl_proxy *p) {
  (void)d;
  (void)p;
}
static void on_ptr_axis_src(void *d, struct wl_proxy *p, uint32_t s) {
  (void)d;
  (void)p;
  (void)s;
}
static void on_ptr_axis_stop(void *d, struct wl_proxy *p, uint32_t t, uint32_t a) {
  (void)d;
  (void)p;
  (void)t;
  (void)a;
}
static void on_ptr_axis_disc(void *d, struct wl_proxy *p, uint32_t a, int32_t d2) {
  (void)d;
  (void)p;
  (void)a;
  (void)d2;
}
static void (*pointer_listener[])(void) = {
    (void (*)(void))on_ptr_enter,     (void (*)(void))on_ptr_leave,
    (void (*)(void))on_ptr_motion,    (void (*)(void))on_ptr_button,
    (void (*)(void))on_ptr_axis,      (void (*)(void))on_ptr_frame,
    (void (*)(void))on_ptr_axis_src,  (void (*)(void))on_ptr_axis_stop,
    (void (*)(void))on_ptr_axis_disc,
};

static void on_kbd_keymap(void *data, struct wl_proxy *k, uint32_t format, int32_t fd,
                          uint32_t sz) {
  (void)k;
  WaylandBackend *w = (WaylandBackend *)data;
  if (fd < 0)
    return;
  if (format == 1 && sz > 0 && w->xkb_ctx && w->p_xkb_keymap_new_from_string &&
      w->p_xkb_state_new) {
    char *map = (char *)mmap(NULL, sz, PROT_READ, MAP_PRIVATE, fd, 0);
    if (map != MAP_FAILED) {
      if (w->xkb_state) {
        w->p_xkb_state_unref(w->xkb_state);
        w->xkb_state = NULL;
      }
      if (w->xkb_keymap) {
        w->p_xkb_keymap_unref(w->xkb_keymap);
        w->xkb_keymap = NULL;
      }
      w->xkb_keymap = w->p_xkb_keymap_new_from_string(w->xkb_ctx, map, 1, 0);
      if (w->xkb_keymap)
        w->xkb_state = w->p_xkb_state_new(w->xkb_keymap);
      munmap(map, sz);
    }
  }
  close(fd);
}
static void on_kbd_enter(void *data, struct wl_proxy *k, uint32_t s, struct wl_proxy *su,
                         struct wl_array *keys) {
  (void)k;
  (void)su;
  (void)keys;
  ((WaylandBackend *)data)->last_serial = s;
}
static void on_kbd_leave(void *d, struct wl_proxy *k, uint32_t s, struct wl_proxy *su) {
  (void)d;
  (void)k;
  (void)s;
  (void)su;
}
static void on_kbd_key(void *data, struct wl_proxy *k, uint32_t s, uint32_t t, uint32_t key,
                       uint32_t state) {
  (void)k;
  (void)t;
  WaylandBackend *w = (WaylandBackend *)data;
  w->last_serial = s;
  if (state != 1)
    return;

  switch (key) {
  case 1:
    w->key_pressed = UI_KEY_ESC;
    return;
  case 14:
    w->key_pressed = UI_KEY_BACKSPACE;
    return;
  case 15:
    w->key_pressed = UI_KEY_TAB;
    return;
  case 28:
    w->key_pressed = UI_KEY_ENTER;
    return;
  case 96:
    w->key_pressed = UI_KEY_ENTER;
    return;
  case 111:
    w->key_pressed = UI_KEY_DELETE;
    return;
  case 105:
    w->key_pressed = UI_KEY_LEFT;
    return;
  case 106:
    w->key_pressed = UI_KEY_RIGHT;
    return;
  case 102:
    w->key_pressed = UI_KEY_HOME;
    return;
  case 107:
    w->key_pressed = UI_KEY_END;
    return;
  case 103:
    w->key_pressed = UI_KEY_UP;
    return;
  case 108:
    w->key_pressed = UI_KEY_DOWN;
    return;
  case 88:
    w->key_pressed = UI_KEY_F12;
    return;
  default:
    break;
  }

  if (w->mods & UI_MOD_CTRL) {
    static const unsigned char evdev_map[58] = {
        [2] = '1',  [3] = '2',  [4] = '3',  [5] = '4',  [6] = '5',  [7] = '6',  [8] = '7',
        [9] = '8',  [10] = '9', [11] = '0', [16] = 'Q', [17] = 'W', [18] = 'E', [19] = 'R',
        [20] = 'T', [21] = 'Y', [22] = 'U', [23] = 'I', [24] = 'O', [25] = 'P', [30] = 'A',
        [31] = 'S', [32] = 'D', [33] = 'F', [34] = 'G', [35] = 'H', [36] = 'J', [37] = 'K',
        [38] = 'L', [44] = 'Z', [45] = 'X', [46] = 'C', [47] = 'V', [48] = 'B', [49] = 'N',
        [50] = 'M', [57] = ' ',
    };
    if (key < 58 && evdev_map[key]) {
      w->key_pressed = (int)evdev_map[key];
    }
    return;
  }

  if (w->mods & UI_MOD_ALT) {
    return;
  }

  if (w->xkb_state && w->p_xkb_state_key_get_utf8) {
    char buf[16] = {0};
    int n = w->p_xkb_state_key_get_utf8(w->xkb_state, key + 8, buf, sizeof(buf));
    if (n > 0 && (uint8_t)buf[0] >= 0x20 && buf[0] != 0x7F) {
      if (w->text_len + n <= (int)sizeof(w->text_utf8)) {
        memcpy(w->text_utf8 + w->text_len, buf, (size_t)n);
        w->text_len += n;
      }
    }
  }
}
static void on_kbd_mods(void *data, struct wl_proxy *k, uint32_t s, uint32_t dep, uint32_t lat,
                        uint32_t lck, uint32_t grp) {
  (void)k;
  (void)s;
  WaylandBackend *w = (WaylandBackend *)data;
  if (w->xkb_state && w->p_xkb_state_update_mask) {
    w->p_xkb_state_update_mask(w->xkb_state, dep, lat, lck, 0, 0, grp);
    int m = 0;
    if (w->p_xkb_state_mod_name_is_active) {
      if (w->p_xkb_state_mod_name_is_active(w->xkb_state, "Shift", 8) > 0)
        m |= UI_MOD_SHIFT;
      if (w->p_xkb_state_mod_name_is_active(w->xkb_state, "Control", 8) > 0)
        m |= UI_MOD_CTRL;
      if (w->p_xkb_state_mod_name_is_active(w->xkb_state, "Mod1", 8) > 0)
        m |= UI_MOD_ALT;
    }
    w->mods = m;
  }
}
static void on_kbd_rep(void *d, struct wl_proxy *k, int32_t r, int32_t del) {
  (void)d;
  (void)k;
  (void)r;
  (void)del;
}
static void (*keyboard_listener[])(void) = {
    (void (*)(void))on_kbd_keymap, (void (*)(void))on_kbd_enter, (void (*)(void))on_kbd_leave,
    (void (*)(void))on_kbd_key,    (void (*)(void))on_kbd_mods,  (void (*)(void))on_kbd_rep,
};

static void on_seat_caps(void *data, struct wl_proxy *seat, uint32_t caps) {
  WaylandBackend *w = (WaylandBackend *)data;
  if ((caps & WL_SEAT_CAP_POINTER) && !w->pointer) {
    w->pointer = w->wl_proxy_marshal_flags(seat, 0, w->iface_pointer, w->wl_proxy_get_version(seat),
                                           0, NULL);
    if (w->pointer)
      w->wl_proxy_add_listener(w->pointer, pointer_listener, w);
  }
  if ((caps & WL_SEAT_CAP_KEYBOARD) && !w->keyboard) {
    w->keyboard = w->wl_proxy_marshal_flags(seat, 1, w->iface_keyboard,
                                            w->wl_proxy_get_version(seat), 0, NULL);
    if (w->keyboard)
      w->wl_proxy_add_listener(w->keyboard, keyboard_listener, w);
  }
}
static void on_seat_name(void *d, struct wl_proxy *s, const char *name) {
  (void)d;
  (void)s;
  (void)name;
}
static void (*seat_listener[])(void) = {(void (*)(void))on_seat_caps, (void (*)(void))on_seat_name};

/* Wayland IME (zwp_text_input_v3) listeners */
static void on_ti_enter(void *d, struct wl_proxy *ti, struct wl_proxy *surf) {
  (void)d;
  (void)ti;
  (void)surf;
}
static void on_ti_leave(void *d, struct wl_proxy *ti, struct wl_proxy *surf) {
  (void)ti;
  (void)surf;
  WaylandBackend *w = (WaylandBackend *)d;
  w->ime_preedit_len = 0;
  w->ime_preedit_utf8[0] = '\0';
  w->ime_pending_preedit[0] = '\0';
  w->ime_has_preedit = 0;
  w->ime_pending_commit[0] = '\0';
  w->ime_has_commit = 0;
}
static void on_ti_preedit(void *d, struct wl_proxy *ti, const char *text, int32_t cb, int32_t ce) {
  (void)ti;
  (void)cb;
  (void)ce;
  WaylandBackend *w = (WaylandBackend *)d;
  if (text && text[0]) {
    snprintf(w->ime_pending_preedit, sizeof(w->ime_pending_preedit), "%s", text);
  } else {
    w->ime_pending_preedit[0] = '\0';
  }
  w->ime_has_preedit = 1;
}
static void on_ti_commit_str(void *d, struct wl_proxy *ti, const char *text) {
  (void)ti;
  WaylandBackend *w = (WaylandBackend *)d;
  if (text && text[0]) {
    snprintf(w->ime_pending_commit, sizeof(w->ime_pending_commit), "%s", text);
    w->ime_has_commit = 1;
  }
}
static void on_ti_del_surr(void *d, struct wl_proxy *ti, uint32_t before, uint32_t after) {
  (void)d;
  (void)ti;
  (void)before;
  (void)after;
}
static void on_ti_done(void *d, struct wl_proxy *ti, uint32_t serial) {
  (void)ti;
  (void)serial;
  WaylandBackend *w = (WaylandBackend *)d;
  if (w->ime_has_preedit) {
    size_t pn = strlen(w->ime_pending_preedit);
    if (pn >= sizeof(w->ime_preedit_utf8))
      pn = sizeof(w->ime_preedit_utf8) - 1;
    memcpy(w->ime_preedit_utf8, w->ime_pending_preedit, pn);
    w->ime_preedit_utf8[pn] = '\0';
    w->ime_preedit_len = (int)pn;
    w->ime_has_preedit = 0;
    w->ime_pending_preedit[0] = '\0';
  }
  if (w->ime_has_commit) {
    size_t n = strlen(w->ime_pending_commit);
    if (n > 0 && w->text_len + (int)n < (int)sizeof(w->text_utf8) - 1) {
      memcpy(w->text_utf8 + w->text_len, w->ime_pending_commit, n);
      w->text_len += (int)n;
      w->text_utf8[w->text_len] = '\0';
    }
    w->ime_has_commit = 0;
    w->ime_pending_commit[0] = '\0';
    w->ime_preedit_len = 0;
    w->ime_preedit_utf8[0] = '\0';
  }
}
static void (*text_input_listener[])(void) = {
    (void (*)(void))on_ti_enter,      (void (*)(void))on_ti_leave,    (void (*)(void))on_ti_preedit,
    (void (*)(void))on_ti_commit_str, (void (*)(void))on_ti_del_surr, (void (*)(void))on_ti_done,
};

static void on_registry_global(void *data, struct wl_proxy *reg, uint32_t name, const char *iface,
                               uint32_t version) {
  WaylandBackend *w = (WaylandBackend *)data;
  if (strcmp(iface, "wl_compositor") == 0) {
    uint32_t v = version < 6 ? version : 6;
    w->compositor =
        w->wl_proxy_marshal_flags(reg, 0, w->iface_compositor, v, 0, name, iface, v, NULL);
  } else if (strcmp(iface, "wl_output") == 0 && w->iface_output && w->output_count < 16) {
    uint32_t v = version < 2 ? version : 2;
    struct wl_proxy *out =
        w->wl_proxy_marshal_flags(reg, 0, w->iface_output, v, 0, name, iface, v, NULL);
    if (out) {
      int idx = w->output_count++;
      w->outputs[idx].proxy = out;
      w->outputs[idx].name = name;
      w->outputs[idx].scale = 1;
      w->outputs[idx].entered = 0;
      w->wl_proxy_add_listener(out, output_listener, w);
    }
  } else if (strcmp(iface, "wl_shm") == 0) {
    w->shm = w->wl_proxy_marshal_flags(reg, 0, w->iface_shm, 1, 0, name, iface, 1, NULL);
  } else if (strcmp(iface, "xdg_wm_base") == 0) {
    w->xdg_wm_base =
        w->wl_proxy_marshal_flags(reg, 0, &xdg_wm_base_iface, 1, 0, name, iface, 1, NULL);
    if (w->xdg_wm_base)
      w->wl_proxy_add_listener(w->xdg_wm_base, xdg_wm_base_listener, w);
  } else if (strcmp(iface, "wl_seat") == 0 && !w->seat) {
    uint32_t v = version < 5 ? version : 5;
    w->seat = w->wl_proxy_marshal_flags(reg, 0, w->iface_seat, v, 0, name, iface, v, NULL);
    if (w->seat)
      w->wl_proxy_add_listener(w->seat, seat_listener, w);
  } else if (strcmp(iface, "wl_data_device_manager") == 0 && !w->data_dev_mgr &&
             w->iface_data_dev_mgr) {
    uint32_t v = version < 3 ? version : 3;
    w->data_dev_mgr =
        w->wl_proxy_marshal_flags(reg, 0, w->iface_data_dev_mgr, v, 0, name, iface, v, NULL);
  } else if (strcmp(iface, "wp_fractional_scale_manager_v1") == 0 && !w->frac_mgr) {
    w->frac_mgr = w->wl_proxy_marshal_flags(reg, 0, &wp_fractional_scale_mgr_iface, 1, 0, name,
                                            iface, 1, NULL);
  } else if (strcmp(iface, "wp_viewporter") == 0 && !w->viewporter) {
    w->viewporter =
        w->wl_proxy_marshal_flags(reg, 0, &wp_viewporter_iface, 1, 0, name, iface, 1, NULL);
  } else if (strcmp(iface, "zxdg_decoration_manager_v1") == 0 && !w->decor_mgr) {
    w->decor_mgr =
        w->wl_proxy_marshal_flags(reg, 0, &zxdg_decor_mgr_iface, 1, 0, name, iface, 1, NULL);
  } else if (strcmp(iface, "xdg_toplevel_icon_manager_v1") == 0 && !w->icon_mgr) {
    w->icon_mgr =
        w->wl_proxy_marshal_flags(reg, 0, &xdg_icon_mgr_iface, 1, 0, name, iface, 1, NULL);
    if (w->icon_mgr)
      w->wl_proxy_add_listener(w->icon_mgr, icon_mgr_listener, w);
  } else if (strcmp(iface, "wp_cursor_shape_manager_v1") == 0 && !w->cursor_mgr) {
    w->cursor_mgr =
        w->wl_proxy_marshal_flags(reg, 0, &wp_cursor_shape_mgr_iface, 1, 0, name, iface, 1, NULL);
  } else if (strcmp(iface, "zwp_text_input_manager_v3") == 0 && !w->text_input_mgr) {
    w->text_input_mgr =
        w->wl_proxy_marshal_flags(reg, 0, &zwp_text_input_mgr_v3_iface, 1, 0, name, iface, 1, NULL);
  }
}
static void on_registry_remove(void *d, struct wl_proxy *r, uint32_t n) {
  (void)d;
  (void)r;
  (void)n;
}
static void (*registry_listener[])(void) = {(void (*)(void))on_registry_global,
                                            (void (*)(void))on_registry_remove};

static void on_buf_release0(void *data, struct wl_proxy *b) {
  (void)b;
  ((WaylandBackend *)data)->buf_busy[0] = 0;
}
static void on_buf_release1(void *data, struct wl_proxy *b) {
  (void)b;
  ((WaylandBackend *)data)->buf_busy[1] = 0;
}
static void (*buf_listener0[])(void) = {(void (*)(void))on_buf_release0};
static void (*buf_listener1[])(void) = {(void (*)(void))on_buf_release1};

static void on_frame_done(void *data, struct wl_proxy *cb, uint32_t time) {
  (void)time;
  WaylandBackend *w = (WaylandBackend *)data;
  if (cb)
    w->wl_proxy_destroy(cb);
  if (cb == w->frame_cb)
    w->frame_cb = NULL;
  w->frame_pending = 0;
}
static void (*frame_cb_listener[])(void) = {(void (*)(void))on_frame_done};

static void request_frame_callback(WaylandBackend *w) {
  if (!w->vsync || w->frame_cb || !w->iface_callback)
    return;
  uint32_t sv = w->wl_proxy_get_version(w->surface);
  struct wl_proxy *cb = w->wl_proxy_marshal_flags(w->surface, 3, w->iface_callback, sv, 0, NULL);
  if (cb) {
    w->wl_proxy_add_listener(cb, frame_cb_listener, w);
    w->frame_cb = cb;
    w->frame_pending = 1;
  }
}

WaylandBackend *wayland_backend_open(int use_egl, int width, int height, const char *title,
                                     int threads, int vsync, float scale_override, int decor_mode,
                                     int resizable, char *err, int err_len) {
  signal(SIGPIPE, SIG_IGN);
  WaylandBackend *w = (WaylandBackend *)calloc(1, sizeof(WaylandBackend));
  if (!w)
    return NULL;
  w->use_vk = (use_egl == 2) ? 1 : 0;
  w->use_egl = (use_egl == 1) ? 1 : 0;
  w->vsync = vsync;
  wl_state_init(&w->st, width, height, 0, 0, decor_mode, scale_override);
  if (!resizable) {
    wl_state_set_resizable(&w->st, 0);
  }
  w->width = w->st.width;
  w->height = w->st.height;
  w->saved_normal_w = w->st.saved_normal_w;
  w->saved_normal_h = w->st.saved_normal_h;
  w->scale_override = scale_override;
  w->scale = w->st.scale;
  w->pending_scale = w->scale;
  w->shm_fd = -1;
  w->last_cursor = -1;
  w->decor_mode = decor_mode;
  w->is_csd = w->st.is_csd;

  w->xkb_lib = dlopen("libxkbcommon.so.0", RTLD_LAZY | RTLD_LOCAL);
  if (w->xkb_lib) {
    w->p_xkb_context_new = dlsym(w->xkb_lib, "xkb_context_new");
    w->p_xkb_context_unref = dlsym(w->xkb_lib, "xkb_context_unref");
    w->p_xkb_keymap_new_from_string = dlsym(w->xkb_lib, "xkb_keymap_new_from_string");
    w->p_xkb_keymap_unref = dlsym(w->xkb_lib, "xkb_keymap_unref");
    w->p_xkb_state_new = dlsym(w->xkb_lib, "xkb_state_new");
    w->p_xkb_state_unref = dlsym(w->xkb_lib, "xkb_state_unref");
    w->p_xkb_state_update_mask = dlsym(w->xkb_lib, "xkb_state_update_mask");
    w->p_xkb_state_key_get_utf8 = dlsym(w->xkb_lib, "xkb_state_key_get_utf8");
    w->p_xkb_state_mod_name_is_active = dlsym(w->xkb_lib, "xkb_state_mod_name_is_active");
    if (w->p_xkb_context_new)
      w->xkb_ctx = w->p_xkb_context_new(0);
  }

  w->wl_lib = dlopen("libwayland-client.so.0", RTLD_LAZY | RTLD_LOCAL);
  if (!w->wl_lib) {
    snprintf(err, (size_t)err_len, "libwayland-client.so.0 not found");
    wayland_backend_close(w);
    return NULL;
  }

  w->wl_display_connect = dlsym(w->wl_lib, "wl_display_connect");
  w->wl_display_disconnect = dlsym(w->wl_lib, "wl_display_disconnect");
  w->wl_display_dispatch = dlsym(w->wl_lib, "wl_display_dispatch");
  w->wl_display_dispatch_pending = dlsym(w->wl_lib, "wl_display_dispatch_pending");
  w->wl_display_prepare_read = dlsym(w->wl_lib, "wl_display_prepare_read");
  w->wl_display_read_events = dlsym(w->wl_lib, "wl_display_read_events");
  w->wl_display_cancel_read = dlsym(w->wl_lib, "wl_display_cancel_read");
  w->wl_display_roundtrip = dlsym(w->wl_lib, "wl_display_roundtrip");
  w->wl_display_flush = dlsym(w->wl_lib, "wl_display_flush");
  w->wl_display_get_fd = dlsym(w->wl_lib, "wl_display_get_fd");
  w->wl_proxy_add_listener = dlsym(w->wl_lib, "wl_proxy_add_listener");
  w->wl_proxy_destroy = dlsym(w->wl_lib, "wl_proxy_destroy");
  w->wl_proxy_get_version = dlsym(w->wl_lib, "wl_proxy_get_version");
  w->wl_proxy_marshal_flags = dlsym(w->wl_lib, "wl_proxy_marshal_flags");

  w->iface_registry = dlsym(w->wl_lib, "wl_registry_interface");
  w->iface_compositor = dlsym(w->wl_lib, "wl_compositor_interface");
  w->iface_shm = dlsym(w->wl_lib, "wl_shm_interface");
  w->iface_shm_pool = dlsym(w->wl_lib, "wl_shm_pool_interface");
  w->iface_buffer = dlsym(w->wl_lib, "wl_buffer_interface");
  w->iface_surface = dlsym(w->wl_lib, "wl_surface_interface");
  w->iface_seat = dlsym(w->wl_lib, "wl_seat_interface");
  w->iface_pointer = dlsym(w->wl_lib, "wl_pointer_interface");
  w->iface_keyboard = dlsym(w->wl_lib, "wl_keyboard_interface");
  w->iface_callback = dlsym(w->wl_lib, "wl_callback_interface");
  w->iface_data_dev_mgr = dlsym(w->wl_lib, "wl_data_device_manager_interface");
  w->iface_data_dev = dlsym(w->wl_lib, "wl_data_device_interface");
  w->iface_data_src = dlsym(w->wl_lib, "wl_data_source_interface");
  w->iface_data_offer = dlsym(w->wl_lib, "wl_data_offer_interface");
  w->iface_output = dlsym(w->wl_lib, "wl_output_interface");

  if (!w->wl_display_connect || !w->wl_proxy_marshal_flags) {
    snprintf(err, (size_t)err_len, "libwayland-client.so.0 too old (needs >= 1.20)");
    wayland_backend_close(w);
    return NULL;
  }

  w->display = w->wl_display_connect(NULL);
  if (!w->display) {
    snprintf(err, (size_t)err_len,
             "Wayland display unavailable (WAYLAND_DISPLAY not set or compositor unreachable)");
    wayland_backend_close(w);
    return NULL;
  }

  w->registry =
      w->wl_proxy_marshal_flags((struct wl_proxy *)w->display, 1, w->iface_registry, 1, 0, NULL);
  w->wl_proxy_add_listener(w->registry, registry_listener, w);
  w->wl_display_roundtrip(w->display);

  if (!w->compositor || !w->xdg_wm_base || (!use_egl && !w->shm)) {
    snprintf(err, (size_t)err_len, "Wayland compositor missing xdg_wm_base or wl_shm");
    wayland_backend_close(w);
    return NULL;
  }

  /* Native Wayland Clipboard device */
  if (w->data_dev_mgr && w->seat && w->iface_data_dev) {
    w->data_device =
        w->wl_proxy_marshal_flags(w->data_dev_mgr, 1 /* get_data_device */, w->iface_data_dev,
                                  w->wl_proxy_get_version(w->data_dev_mgr), 0, NULL, w->seat);
    if (w->data_device)
      w->wl_proxy_add_listener(w->data_device, data_device_listener, w);
  }

  w->surface = w->wl_proxy_marshal_flags(w->compositor, 0, w->iface_surface,
                                         w->wl_proxy_get_version(w->compositor), 0, NULL);
  if (w->surface) {
    w->wl_proxy_add_listener(w->surface, surface_listener, w);
  }

  /* HiDPI fractional scaling & viewporter */
  if (w->viewporter) {
    w->viewport = w->wl_proxy_marshal_flags(w->viewporter, 1 /* get_viewport */, &wp_viewport_iface,
                                            1, 0, NULL, w->surface);
  }
  if (w->frac_mgr && w->viewporter) {
    w->frac_scale = w->wl_proxy_marshal_flags(w->frac_mgr, 1 /* get_fractional_scale */,
                                              &wp_fractional_scale_iface, 1, 0, NULL, w->surface);
    if (w->frac_scale)
      w->wl_proxy_add_listener(w->frac_scale, frac_scale_listener, w);
  }

  w->xdg_surface =
      w->wl_proxy_marshal_flags(w->xdg_wm_base, 2, &xdg_surface_iface, 1, 0, NULL, w->surface);
  w->wl_proxy_add_listener(w->xdg_surface, xdg_surface_listener, w);
  w->xdg_toplevel = w->wl_proxy_marshal_flags(w->xdg_surface, 1, &xdg_toplevel_iface, 1, 0, NULL);
  w->wl_proxy_add_listener(w->xdg_toplevel, xdg_toplevel_listener, w);
  w->wl_proxy_marshal_flags(w->xdg_toplevel, 2, NULL, 1, 0, title);
  w->wl_proxy_marshal_flags(w->xdg_toplevel, 3, NULL, 1, 0, "tiven");
  w->wl_proxy_marshal_flags(w->xdg_toplevel, 8 /* set_min_size */, NULL, 1, 0, (int32_t)w->st.min_w,
                            (int32_t)w->st.min_h);
  if (w->st.max_w > 0 || w->st.max_h > 0) {
    w->wl_proxy_marshal_flags(w->xdg_toplevel, 7 /* set_max_size */, NULL, 1, 0,
                              (int32_t)w->st.max_w, (int32_t)w->st.max_h);
  }
  if (w->decor_mgr) {
    w->toplevel_decor =
        w->wl_proxy_marshal_flags(w->decor_mgr, 1 /* get_toplevel_decoration */,
                                  &zxdg_toplevel_decor_iface, 1, 0, NULL, w->xdg_toplevel);
    if (w->toplevel_decor) {
      w->wl_proxy_add_listener(w->toplevel_decor, decor_listener, w);
      uint32_t req_mode =
          (decor_mode == UI_DECOR_CSD || decor_mode == UI_DECOR_NONE) ? 1u : 2u; /* 1=CSD, 2=SSD */
      w->wl_proxy_marshal_flags(w->toplevel_decor, 1 /* set_mode */, NULL, 1, 0, req_mode);
    }
  } else {
    /* Compositor has no xdg-decoration protocol -> fallback to CSD unless SSD/NONE forced */
    w->is_csd = (decor_mode == UI_DECOR_SSD || decor_mode == UI_DECOR_NONE) ? 0 : 1;
    w->st.is_csd = w->is_csd;
  }
  w->wl_proxy_marshal_flags(w->surface, 6, NULL, w->wl_proxy_get_version(w->surface), 0);

  for (int i = 0; i < 10 && !w->configured; i++) {
    w->wl_display_roundtrip(w->display);
  }

  w->scale = w->pending_scale > 0.1f ? w->pending_scale : 1.0f;
  w->scale120 = w->pending_scale120;
  w->st.scale = w->scale;
  w->st.scale120 = w->scale120;
  w->buf_w = w->width;
  w->buf_h = w->height;
  w->buf_scale = w->scale;
  wl_state_phys_dims(&w->st, &w->phys_w, &w->phys_h);

  if (w->use_vk) {
    w->vk = vk_wl_create(w->display, w->surface, w->phys_w, w->phys_h, vsync, err, err_len);
    if (!w->vk) {
      wayland_backend_close(w);
      return NULL;
    }
    ui_font_init();
    {
      int _aw = 0, _ah = 0;
      w->using_ft_atlas = (font_atlas_pixels(&_aw, &_ah) != NULL && _aw > 0 && _ah > 0);
    }
    if (!vk_wl_has_sdf_pipeline(w->vk) || !w->using_ft_atlas) {
      w->cpu = cpu_renderer_create(w->phys_w, w->phys_h, threads);
    }
    snprintf(w->detail, sizeof(w->detail), "Wayland Vulkan 1.0 [%s] (%s)", vk_wl_mode_desc(w->vk),
             vk_wl_device_name(w->vk));
    update_surface_viewport(w);
  } else if (w->use_egl) {
    if (init_wayland_egl(w, err, err_len) != 0) {
      wayland_backend_close(w);
      return NULL;
    }
  } else {
    w->cpu = cpu_renderer_create(w->phys_w, w->phys_h, threads);
    if (!w->cpu || create_shm_buffers(w) != 0) {
      snprintf(err, (size_t)err_len, "failed to allocate Wayland wl_shm memfd buffers");
      wayland_backend_close(w);
      return NULL;
    }
    snprintf(w->detail, sizeof(w->detail), "Wayland wl_shm dirty-copy (64x32 tiles, %dT SIMD)",
             threads);
  }
  return w;
}

void wayland_backend_close(WaylandBackend *w) {
  if (!w)
    return;
  wayland_popup_close(w);
  if (w->dnd_offer) {
    if (w->dnd_offer->offer && w->wl_proxy_marshal_flags) {
      w->wl_proxy_marshal_flags(w->dnd_offer->offer, 2, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    }
    free(w->dnd_offer);
    w->dnd_offer = NULL;
  }
  free(w->clip_own_data);
  if (w->clip_source)
    w->wl_proxy_marshal_flags(w->clip_source, 1, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
  if (w->sel_offer) {
    w->wl_proxy_marshal_flags(w->sel_offer->offer, 2, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    free(w->sel_offer);
  }
  for (int i = 0; i < 8; i++) {
    if (w->pending_offers[i]) {
      w->wl_proxy_marshal_flags(w->pending_offers[i]->offer, 2, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
      free(w->pending_offers[i]);
    }
  }
  if (w->xkb_state && w->p_xkb_state_unref)
    w->p_xkb_state_unref(w->xkb_state);
  if (w->xkb_keymap && w->p_xkb_keymap_unref)
    w->p_xkb_keymap_unref(w->xkb_keymap);
  if (w->xkb_ctx && w->p_xkb_context_unref)
    w->p_xkb_context_unref(w->xkb_ctx);
  if (w->xkb_lib)
    dlclose(w->xkb_lib);
  if (w->toplevel_icon) {
    w->wl_proxy_marshal_flags(w->toplevel_icon, 0 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->toplevel_icon = NULL;
  }
  if (w->icon_buf) {
    w->wl_proxy_marshal_flags(w->icon_buf, 0 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->icon_buf = NULL;
  }
  if (w->icon_pool) {
    w->wl_proxy_marshal_flags(w->icon_pool, 1 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->icon_pool = NULL;
  }
  if (w->icon_fd > 0) {
    close(w->icon_fd);
    w->icon_fd = 0;
  }
  if (w->icon_mgr) {
    w->wl_proxy_marshal_flags(w->icon_mgr, 0 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->icon_mgr = NULL;
  }
  if (w->text_input) {
    w->wl_proxy_marshal_flags(w->text_input, 0 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->text_input = NULL;
  }
  if (w->text_input_mgr && w->wl_proxy_marshal_flags) {
    w->wl_proxy_marshal_flags(w->text_input_mgr, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->text_input_mgr = NULL;
  }
  if (w->use_vk) {
    if (w->vk) {
      vk_wl_destroy(w->vk);
      w->vk = NULL;
    }
    free(w->vk_img_spans);
    w->vk_img_spans = NULL;
    if (w->cpu) {
      cpu_renderer_destroy(w->cpu);
      w->cpu = NULL;
    }
  } else if (w->use_egl) {
    if (w->p_glDeleteTextures) {
      for (int ti = 1; ti < UI_MAX_TEXTURES; ti++) {
        if (w->img_gl_tex[ti])
          w->p_glDeleteTextures(1, &w->img_gl_tex[ti]);
      }
    }
    if (w->p_glDeleteSync) {
      for (int s = 0; s < 3; s++)
        if (w->vbo_fence[s])
          w->p_glDeleteSync(w->vbo_fence[s]);
    }
    if (w->p_eglMakeCurrent && w->egl_dpy)
      w->p_eglMakeCurrent(w->egl_dpy, NULL, NULL, NULL);
    if (w->p_eglDestroySurface && w->egl_surf)
      w->p_eglDestroySurface(w->egl_dpy, w->egl_surf);
    if (w->p_eglDestroyContext && w->egl_ctx)
      w->p_eglDestroyContext(w->egl_dpy, w->egl_ctx);
    if (w->p_eglTerminate && w->egl_dpy)
      w->p_eglTerminate(w->egl_dpy);
    if (w->p_wl_egl_window_destroy && w->wl_egl_win)
      w->p_wl_egl_window_destroy(w->wl_egl_win);
    free(w->inst_buf);
    free(w->prev_inst_buf);
    free(w->draw_inst_buf);
    if (w->gles_lib)
      dlclose(w->gles_lib);
    if (w->egl_lib)
      dlclose(w->egl_lib);
    if (w->wl_egl_lib)
      dlclose(w->wl_egl_lib);
  } else {
    if (w->wl_buf[0])
      w->wl_proxy_marshal_flags(w->wl_buf[0], 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->wl_buf[1])
      w->wl_proxy_marshal_flags(w->wl_buf[1], 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->shm_pool) {
      w->wl_proxy_marshal_flags(w->shm_pool, 1, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
      w->shm_pool = NULL;
    }
    if (w->shm_map)
      munmap(w->shm_map, w->shm_cap);
    if (w->shm_fd >= 0)
      close(w->shm_fd);
    if (w->cpu) {
      cpu_renderer_destroy(w->cpu);
      w->cpu = NULL;
    }
  }
  if (w->frame_cb && w->wl_proxy_destroy) {
    w->wl_proxy_destroy(w->frame_cb);
    w->frame_cb = NULL;
  }
  if (w->wl_proxy_marshal_flags) {
    if (w->cursor_dev)
      w->wl_proxy_marshal_flags(w->cursor_dev, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->cursor_mgr)
      w->wl_proxy_marshal_flags(w->cursor_mgr, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->toplevel_decor)
      w->wl_proxy_marshal_flags(w->toplevel_decor, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->decor_mgr)
      w->wl_proxy_marshal_flags(w->decor_mgr, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->frac_scale)
      w->wl_proxy_marshal_flags(w->frac_scale, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->frac_mgr)
      w->wl_proxy_marshal_flags(w->frac_mgr, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->viewport)
      w->wl_proxy_marshal_flags(w->viewport, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->viewporter)
      w->wl_proxy_marshal_flags(w->viewporter, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->xdg_toplevel)
      w->wl_proxy_marshal_flags(w->xdg_toplevel, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->xdg_surface)
      w->wl_proxy_marshal_flags(w->xdg_surface, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    if (w->surface)
      w->wl_proxy_marshal_flags(w->surface, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
  }
  if (w->wl_proxy_destroy) {
    if (w->data_device)
      w->wl_proxy_destroy(w->data_device);
    if (w->data_dev_mgr)
      w->wl_proxy_destroy(w->data_dev_mgr);
    if (w->pointer)
      w->wl_proxy_destroy(w->pointer);
    if (w->keyboard)
      w->wl_proxy_destroy(w->keyboard);
    if (w->seat)
      w->wl_proxy_destroy(w->seat);
    for (int i = 0; i < w->output_count; i++) {
      if (w->outputs[i].proxy)
        w->wl_proxy_destroy(w->outputs[i].proxy);
    }
    if (w->xdg_wm_base)
      w->wl_proxy_destroy(w->xdg_wm_base);
    if (w->shm)
      w->wl_proxy_destroy(w->shm);
    if (w->compositor)
      w->wl_proxy_destroy(w->compositor);
    if (w->registry)
      w->wl_proxy_destroy(w->registry);
  }
  if (w->display && w->wl_display_disconnect)
    w->wl_display_disconnect(w->display);
  if (w->wl_lib)
    dlclose(w->wl_lib);
  free(w);
}
