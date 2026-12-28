/* Wayland wl_data_device clipboard and drag-and-drop handling. */
static void on_offer_mime(void *data, struct wl_proxy *offer, const char *mime) {
  (void)offer;
  OfferTrack *ot = (OfferTrack *)data;
  if (!mime)
    return;
  if (strcmp(mime, "text/uri-list") == 0) {
    snprintf(ot->uri_mime, sizeof(ot->uri_mime), "%s", mime);
  } else if (strcmp(mime, "text/plain;charset=utf-8") == 0) {
    snprintf(ot->mime, sizeof(ot->mime), "%s", mime);
  } else if (strcmp(mime, "UTF8_STRING") == 0 &&
             strcmp(ot->mime, "text/plain;charset=utf-8") != 0) {
    snprintf(ot->mime, sizeof(ot->mime), "%s", mime);
  } else if (!ot->mime[0] && strcmp(mime, "text/plain") == 0) {
    snprintf(ot->mime, sizeof(ot->mime), "%s", mime);
  }
}
static void on_offer_src_actions(void *d, struct wl_proxy *o, uint32_t a) {
  (void)d;
  (void)o;
  (void)a;
}
static void on_offer_action(void *d, struct wl_proxy *o, uint32_t a) {
  (void)d;
  (void)o;
  (void)a;
}
static void (*data_offer_listener[])(void) = {
    (void (*)(void))on_offer_mime,
    (void (*)(void))on_offer_src_actions,
    (void (*)(void))on_offer_action,
};

static void on_data_device_offer(void *data, struct wl_proxy *dev, struct wl_proxy *offer) {
  (void)dev;
  WaylandBackend *w = (WaylandBackend *)data;
  if (!offer)
    return;
  OfferTrack *ot = (OfferTrack *)calloc(1, sizeof(OfferTrack));
  if (!ot)
    return;
  ot->w = w;
  ot->offer = offer;
  w->wl_proxy_add_listener(offer, data_offer_listener, ot);
  for (int i = 0; i < 8; i++) {
    if (!w->pending_offers[i]) {
      w->pending_offers[i] = ot;
      return;
    }
  }
  /* Slot full: evict oldest */
  if (w->pending_offers[0]) {
    if (w->pending_offers[0] != w->sel_offer) {
      w->wl_proxy_marshal_flags(w->pending_offers[0]->offer, 2 /* destroy */, NULL, 1,
                                WL_MARSHAL_FLAG_DESTROY);
      free(w->pending_offers[0]);
    }
  }
  w->pending_offers[0] = ot;
}
static const char *offer_best_dnd_mime(const OfferTrack *ot) {
  if (!ot)
    return NULL;
  if (ot->uri_mime[0])
    return ot->uri_mime;
  if (ot->mime[0])
    return ot->mime;
  return NULL;
}

static void on_dd_enter(void *data, struct wl_proxy *dev, uint32_t serial, struct wl_proxy *surf,
                        int32_t x, int32_t y, struct wl_proxy *offer) {
  (void)dev;
  (void)surf;
  WaylandBackend *w = (WaylandBackend *)data;
  if (w->dnd_offer && w->dnd_offer->offer != offer) {
    w->wl_proxy_marshal_flags(w->dnd_offer->offer, 2 /* destroy */, NULL, 1,
                              WL_MARSHAL_FLAG_DESTROY);
    free(w->dnd_offer);
    w->dnd_offer = NULL;
  }
  for (int i = 0; i < 8; i++) {
    if (w->pending_offers[i] && w->pending_offers[i]->offer == offer) {
      w->dnd_offer = w->pending_offers[i];
      w->pending_offers[i] = NULL;
      break;
    }
  }
  w->dnd_serial = serial;
  w->dnd_x = x >> 8;
  w->dnd_y = y >> 8;
  const char *m = offer_best_dnd_mime(w->dnd_offer);
  if (w->dnd_offer && m) {
    w->dnd_active = 1;
    uint32_t ver = w->wl_proxy_get_version(w->dnd_offer->offer);
    w->wl_proxy_marshal_flags(w->dnd_offer->offer, 0 /* accept */, NULL, ver, 0, serial, m);
    if (ver >= 3) {
      w->wl_proxy_marshal_flags(w->dnd_offer->offer, 4 /* set_actions */, NULL, ver, 0,
                                3u /* COPY|MOVE */, 1u /* COPY */);
    }
  } else {
    w->dnd_active = 0;
    if (w->dnd_offer) {
      uint32_t ver = w->wl_proxy_get_version(w->dnd_offer->offer);
      w->wl_proxy_marshal_flags(w->dnd_offer->offer, 0 /* accept */, NULL, ver, 0, serial,
                                (const char *)NULL);
    }
  }
}

static void on_dd_leave(void *data, struct wl_proxy *dev) {
  (void)dev;
  WaylandBackend *w = (WaylandBackend *)data;
  w->dnd_active = 0;
  if (w->dnd_offer) {
    w->wl_proxy_marshal_flags(w->dnd_offer->offer, 2 /* destroy */, NULL, 1,
                              WL_MARSHAL_FLAG_DESTROY);
    free(w->dnd_offer);
    w->dnd_offer = NULL;
  }
}

static void on_dd_motion(void *data, struct wl_proxy *dev, uint32_t t, int32_t x, int32_t y) {
  (void)dev;
  (void)t;
  WaylandBackend *w = (WaylandBackend *)data;
  w->dnd_x = x >> 8;
  w->dnd_y = y >> 8;
  if (w->dnd_offer) {
    const char *m = offer_best_dnd_mime(w->dnd_offer);
    uint32_t ver = w->wl_proxy_get_version(w->dnd_offer->offer);
    w->wl_proxy_marshal_flags(w->dnd_offer->offer, 0 /* accept */, NULL, ver, 0, w->dnd_serial, m);
    if (m)
      w->dnd_active = 1;
  }
}

static void on_dd_drop(void *data, struct wl_proxy *dev) {
  (void)dev;
  WaylandBackend *w = (WaylandBackend *)data;
  w->dnd_active = 0;
  if (!w->dnd_offer)
    return;
  const char *m = offer_best_dnd_mime(w->dnd_offer);
  uint32_t ver = w->wl_proxy_get_version(w->dnd_offer->offer);
  if (m) {
    int fds[2];
    if (pipe(fds) == 0) {
      w->wl_proxy_marshal_flags(w->dnd_offer->offer, 1 /* receive */, NULL, ver, 0, m, fds[1]);
      close(fds[1]);
      w->wl_display_flush(w->display);

      int total = 0;
      struct pollfd pfd = {.fd = fds[0], .events = POLLIN};
      while (total < (int)sizeof(w->dnd_data) - 1) {
        int pr = poll(&pfd, 1, 250);
        if (pr < 0 && errno == EINTR)
          continue;
        if (pr <= 0)
          break;
        ssize_t n =
            read(fds[0], w->dnd_data + total, (size_t)((int)sizeof(w->dnd_data) - 1 - total));
        if (n < 0 && errno == EINTR)
          continue;
        if (n <= 0)
          break;
        total += (int)n;
      }
      close(fds[0]);
      w->dnd_data[total] = '\0';
      w->dnd_len = total;
      if (total > 0)
        w->dnd_dropped = 1;
    }
    if (ver >= 3) {
      w->wl_proxy_marshal_flags(w->dnd_offer->offer, 3 /* finish */, NULL, ver, 0);
    }
  }
  w->wl_proxy_marshal_flags(w->dnd_offer->offer, 2 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
  free(w->dnd_offer);
  w->dnd_offer = NULL;
}
static void on_dd_selection(void *data, struct wl_proxy *dev, struct wl_proxy *offer) {
  (void)dev;
  WaylandBackend *w = (WaylandBackend *)data;
  if (w->sel_offer && w->sel_offer->offer != offer) {
    w->wl_proxy_marshal_flags(w->sel_offer->offer, 2 /* destroy */, NULL, 1,
                              WL_MARSHAL_FLAG_DESTROY);
    free(w->sel_offer);
    w->sel_offer = NULL;
  }
  if (!offer)
    return;
  for (int i = 0; i < 8; i++) {
    if (w->pending_offers[i] && w->pending_offers[i]->offer == offer) {
      w->sel_offer = w->pending_offers[i];
      w->pending_offers[i] = NULL;
      return;
    }
  }
}
static void (*data_device_listener[])(void) = {
    (void (*)(void))on_data_device_offer, (void (*)(void))on_dd_enter,
    (void (*)(void))on_dd_leave,          (void (*)(void))on_dd_motion,
    (void (*)(void))on_dd_drop,           (void (*)(void))on_dd_selection,
};

static void on_ds_target(void *d, struct wl_proxy *s, const char *m) {
  (void)d;
  (void)s;
  (void)m;
}
static void on_ds_send(void *data, struct wl_proxy *src, const char *mime, int32_t fd) {
  (void)src;
  (void)mime;
  WaylandBackend *w = (WaylandBackend *)data;
  if (w->clip_own_data && w->clip_own_len > 0 && fd >= 0) {
    ssize_t written = 0;
    while (written < w->clip_own_len) {
      ssize_t n = write(fd, w->clip_own_data + written, (size_t)(w->clip_own_len - written));
      if (n < 0 && errno == EINTR)
        continue;
      if (n <= 0)
        break;
      written += n;
    }
  }
  if (fd >= 0)
    close(fd);
}
static void on_ds_cancelled(void *data, struct wl_proxy *src) {
  WaylandBackend *w = (WaylandBackend *)data;
  if (src)
    w->wl_proxy_marshal_flags(src, 1 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
  if (w->clip_source == src)
    w->clip_source = NULL;
}
static void on_ds_dnd_drop(void *d, struct wl_proxy *s) {
  (void)d;
  (void)s;
}
static void on_ds_dnd_fin(void *d, struct wl_proxy *s) {
  (void)d;
  (void)s;
}
static void on_ds_action(void *d, struct wl_proxy *s, uint32_t a) {
  (void)d;
  (void)s;
  (void)a;
}
static void (*data_source_listener[])(void) = {
    (void (*)(void))on_ds_target,   (void (*)(void))on_ds_send,    (void (*)(void))on_ds_cancelled,
    (void (*)(void))on_ds_dnd_drop, (void (*)(void))on_ds_dnd_fin, (void (*)(void))on_ds_action,
};

int wayland_clipboard_set(WaylandBackend *w, const char *utf8, int len) {
  if (!w || !w->data_dev_mgr || !w->data_device || !w->iface_data_src || !utf8 || len <= 0)
    return -1;
  free(w->clip_own_data);
  w->clip_own_data = (char *)malloc((size_t)len + 1);
  if (!w->clip_own_data) {
    w->clip_own_len = 0;
    return -1;
  }
  memcpy(w->clip_own_data, utf8, (size_t)len);
  w->clip_own_data[len] = '\0';
  w->clip_own_len = len;

  if (w->clip_source) {
    w->wl_proxy_marshal_flags(w->clip_source, 1 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->clip_source = NULL;
  }
  w->clip_source = w->wl_proxy_marshal_flags(w->data_dev_mgr, 0 /* create_data_source */,
                                             w->iface_data_src, 1, 0, NULL);
  if (!w->clip_source)
    return -1;
  w->wl_proxy_add_listener(w->clip_source, data_source_listener, w);
  w->wl_proxy_marshal_flags(w->clip_source, 0 /* offer */, NULL, 1, 0, "text/plain;charset=utf-8");
  w->wl_proxy_marshal_flags(w->clip_source, 0 /* offer */, NULL, 1, 0, "UTF8_STRING");
  w->wl_proxy_marshal_flags(w->clip_source, 0 /* offer */, NULL, 1, 0, "text/plain");
  w->wl_proxy_marshal_flags(w->data_device, 1 /* set_selection */, NULL, 1, 0, w->clip_source,
                            w->last_serial);
  w->wl_display_flush(w->display);
  return 0;
}

int wayland_clipboard_get(WaylandBackend *w, char *out_buf, int out_cap) {
  if (!w || !out_buf || out_cap <= 1)
    return 0;
  /* Local owner: serve clipboard directly without a round-trip. */
  if (w->clip_source && w->clip_own_data && w->clip_own_len > 0) {
    int n = w->clip_own_len < (out_cap - 1) ? w->clip_own_len : (out_cap - 1);
    memcpy(out_buf, w->clip_own_data, (size_t)n);
    out_buf[n] = '\0';
    return n;
  }
  if (!w->sel_offer || !w->sel_offer->offer || !w->sel_offer->mime[0])
    return 0;

  int fds[2];
  if (pipe(fds) != 0)
    return 0;
  w->wl_proxy_marshal_flags(w->sel_offer->offer, 1 /* receive */, NULL, 1, 0, w->sel_offer->mime,
                            fds[1]);
  close(fds[1]);
  w->wl_display_flush(w->display);

  int total = 0;
  struct pollfd pfd = {.fd = fds[0], .events = POLLIN};
  while (total < out_cap - 1) {
    int pr = poll(&pfd, 1, 200);
    if (pr < 0 && errno == EINTR)
      continue;
    if (pr <= 0)
      break;
    ssize_t n = read(fds[0], out_buf + total, (size_t)(out_cap - 1 - total));
    if (n < 0 && errno == EINTR)
      continue;
    if (n <= 0)
      break;
    total += (int)n;
  }
  close(fds[0]);
  out_buf[total] = '\0';
  return total;
}

int wayland_dnd_take(WaylandBackend *w, char *out_buf, int out_cap) {
  if (!w || !out_buf || out_cap <= 1 || !w->dnd_dropped || w->dnd_len <= 0)
    return 0;
  int n = w->dnd_len < (out_cap - 1) ? w->dnd_len : (out_cap - 1);
  memcpy(out_buf, w->dnd_data, (size_t)n);
  out_buf[n] = '\0';
  w->dnd_dropped = 0;
  w->dnd_len = 0;
  return n;
}
