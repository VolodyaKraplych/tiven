/* Wayland SHM buffers, poll, resize, render dispatch, window actions, xdg_popup, IME. */
static int create_shm_buffers(WaylandBackend *w) {
  if (w->wl_buf[0]) {
    w->wl_proxy_marshal_flags(w->wl_buf[0], 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->wl_buf[0] = NULL;
  }
  if (w->wl_buf[1]) {
    w->wl_proxy_marshal_flags(w->wl_buf[1], 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->wl_buf[1] = NULL;
  }

  int stride_px = 0;
  cpu_renderer_pixels(w->cpu, &stride_px);
  int stride_bytes = stride_px * 4;
  size_t one_buf = (size_t)stride_bytes * (size_t)w->phys_h;
  size_t total = one_buf * 2;

  /* Reuse high-water-mark wl_shm_pool to avoid memfd/mmap overhead during resize. */
  if (!w->shm_pool || !w->shm_map || total > w->shm_cap) {
    if (w->shm_pool) {
      w->wl_proxy_marshal_flags(w->shm_pool, 1, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
      w->shm_pool = NULL;
    }
    if (w->shm_map) {
      munmap(w->shm_map, w->shm_cap);
      w->shm_map = NULL;
    }
    if (w->shm_fd >= 0) {
      close(w->shm_fd);
      w->shm_fd = -1;
    }

    size_t alloc_cap = total + (total >> 1); /* 1.5x headroom */
    if (alloc_cap < 8u * 1024u * 1024u)
      alloc_cap = 8u * 1024u * 1024u;
    int fd = (int)syscall(SYS_memfd_create, "ui_engine_shm", 0);
    if (fd < 0)
      return -1;
    if (ftruncate(fd, (off_t)alloc_cap) < 0) {
      close(fd);
      return -1;
    }
    uint8_t *map = (uint8_t *)mmap(NULL, alloc_cap, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
    if (map == MAP_FAILED) {
      close(fd);
      return -1;
    }

    struct wl_proxy *pool =
        w->wl_proxy_marshal_flags(w->shm, 0, w->iface_shm_pool, 1, 0, NULL, fd, (int32_t)alloc_cap);
    if (!pool) {
      munmap(map, alloc_cap);
      close(fd);
      return -1;
    }
    w->shm_fd = fd;
    w->shm_map = map;
    w->shm_pool = pool;
    w->shm_cap = alloc_cap;
  }

  w->wl_buf[0] =
      w->wl_proxy_marshal_flags(w->shm_pool, 0, w->iface_buffer, 1, 0, NULL, 0, w->phys_w,
                                w->phys_h, stride_bytes, WL_SHM_FORMAT_XRGB8888);
  w->wl_buf[1] =
      w->wl_proxy_marshal_flags(w->shm_pool, 0, w->iface_buffer, 1, 0, NULL, (int32_t)one_buf,
                                w->phys_w, w->phys_h, stride_bytes, WL_SHM_FORMAT_XRGB8888);

  w->wl_proxy_add_listener(w->wl_buf[0], buf_listener0, w);
  w->wl_proxy_add_listener(w->wl_buf[1], buf_listener1, w);

  w->shm_size = total;
  w->shm_stride_bytes = stride_bytes;
  w->buf_busy[0] = w->buf_busy[1] = 0;
  w->buf_init[0] = w->buf_init[1] = 0;
  w->buf_has_dirty[0] = w->buf_has_dirty[1] = 0;
  w->first_frame = 1;
  update_surface_viewport(w);
  return 0;
}

static inline void copy_dirty_rect(uint8_t *dst, int dst_stride_bytes, const uint32_t *src,
                                   int src_stride_px, int x, int y, int w, int h) {
  if (w <= 0 || h <= 0)
    return;
  size_t row_bytes = (size_t)w * 4;
  for (int row = y; row < y + h; row++) {
    memcpy(dst + (size_t)row * (size_t)dst_stride_bytes + (size_t)x * 4,
           src + (size_t)row * (size_t)src_stride_px + (size_t)x, row_bytes);
  }
}

void wayland_backend_poll(WaylandBackend *w, UIInputState *out) {

  while (w->wl_display_prepare_read(w->display) != 0) {
    if (errno != EAGAIN)
      break;
    if (w->wl_display_dispatch_pending(w->display) < 0)
      break;
  }
  int want_write = 0;
  while (w->wl_display_flush(w->display) == -1) {
    if (errno == EAGAIN) {
      want_write = 1;
      break;
    }
    break;
  }
  struct pollfd pfd = {
      .fd = w->wl_display_get_fd(w->display),
      .events = (short)(POLLIN | (want_write ? POLLOUT : 0)),
  };
  int pret = poll(&pfd, 1, 0);
  if (pret > 0 && (pfd.revents & POLLIN)) {
    w->wl_display_read_events(w->display);
  } else {
    w->wl_display_cancel_read(w->display);
  }
  w->wl_display_dispatch_pending(w->display);

  /* Coalesce bursts of wl_pointer axis/motion and xdg_toplevel::configure events before starting
   * the frame */
  for (int burst = 0; burst < 32; burst++) {
    if (w->wl_display_prepare_read(w->display) != 0) {
      w->wl_display_dispatch_pending(w->display);
      continue;
    }
    struct pollfd p2 = {.fd = w->wl_display_get_fd(w->display), .events = POLLIN};
    if (poll(&p2, 1, 0) > 0 && (p2.revents & POLLIN)) {
      w->wl_display_read_events(w->display);
      w->wl_display_dispatch_pending(w->display);
    } else {
      w->wl_display_cancel_read(w->display);
      break;
    }
  }

  if (w->scale_override <= 0.1f && fabsf(w->pending_scale - w->scale) > 0.001f) {
    w->scale = w->pending_scale;
    w->scale120 = w->pending_scale120;
  }

  /* Defer heavy GPU/SHM resize to wayland_backend_render() paced by VSync frame_cb */
  int resized =
      (w->width != w->buf_w || w->height != w->buf_h || fabsf(w->scale - w->buf_scale) > 0.001f);
  if (resized) {
    w->pending_resize = 1;
  }

  out->mouse_x = w->mouse_x;
  out->mouse_y = w->mouse_y;
  out->mouse_down = w->mouse_down;
  out->clicked = w->clicked;
  out->right_clicked = w->right_clicked;
  out->is_csd = w->is_csd;
  out->is_maximized = w->is_maximized;
  out->scroll_y = w->scroll_y;
  out->width = w->width;
  out->height = w->height;
  out->scale = w->scale;
  out->resized = resized;
  out->should_close = w->should_close;
  w->should_close = 0;
  out->key_pressed = w->key_pressed;
  out->mods = w->mods;
  out->text_len = w->text_len;
  if (w->text_len > 0) {
    memcpy(out->text_utf8, w->text_utf8, (size_t)w->text_len);
  }
  out->preedit_len = w->ime_preedit_len;
  if (w->ime_preedit_len > 0) {
    size_t pn = (size_t)w->ime_preedit_len;
    if (pn >= sizeof(out->preedit_utf8))
      pn = sizeof(out->preedit_utf8) - 1;
    memcpy(out->preedit_utf8, w->ime_preedit_utf8, pn);
    out->preedit_utf8[pn] = '\0';
  } else {
    out->preedit_utf8[0] = '\0';
  }
  out->dnd_active = w->dnd_active;
  out->dnd_x = w->dnd_x;
  out->dnd_y = w->dnd_y;
  out->dnd_dropped = w->dnd_dropped;

  w->clicked = 0;
  w->right_clicked = 0;
  w->scroll_y = 0;
  w->key_pressed = 0;
  w->text_len = 0;
}

static void wayland_apply_pending_resize(WaylandBackend *w) {
  if (!w->pending_resize)
    return;
  w->pending_resize = 0;
  if (w->width <= 0 || w->height <= 0)
    return;
  if (w->width == w->buf_w && w->height == w->buf_h && fabsf(w->scale - w->buf_scale) <= 0.001f)
    return;
  w->buf_w = w->width;
  w->buf_h = w->height;
  w->buf_scale = w->scale;
  w->st.width = w->width;
  w->st.height = w->height;
  w->st.scale = w->scale;
  w->st.scale120 = w->scale120;
  wl_state_phys_dims(&w->st, &w->phys_w, &w->phys_h);
  if (w->xdg_surface) {
    w->wl_proxy_marshal_flags(w->xdg_surface, 3 /* set_window_geometry */, NULL,
                              w->wl_proxy_get_version(w->xdg_surface), 0, (int32_t)0, (int32_t)0,
                              (int32_t)w->width, (int32_t)w->height);
  }
  if (w->use_egl) {
    if (w->p_glDeleteSync) {
      for (int s = 0; s < 3; s++) {
        if (w->vbo_fence[s]) {
          w->p_glDeleteSync(w->vbo_fence[s]);
          w->vbo_fence[s] = NULL;
        }
      }
    }
    w->p_wl_egl_window_resize(w->wl_egl_win, w->phys_w, w->phys_h, 0, 0);
    w->egl_force_full = 1;
    w->prev_inst_count = 0;
    memset(w->egl_dirty_hist, 0, sizeof(w->egl_dirty_hist));
    update_surface_viewport(w);
  } else if (w->use_vk) {
    if (w->cpu) {
      cpu_renderer_resize(w->cpu, w->phys_w, w->phys_h);
      cpu_renderer_invalidate(w->cpu);
    }
    vk_wl_resize(w->vk, w->phys_w, w->phys_h);
    w->first_frame = 1;
    w->prev_inst_count = 0;
    w->prev_vk_hash = 0;
    w->prev_vk_cmd_count = 0;
    w->prev_vk_text_len = 0;
    update_surface_viewport(w);
  } else {
    cpu_renderer_resize(w->cpu, w->phys_w, w->phys_h);
    cpu_renderer_invalidate(w->cpu);
    create_shm_buffers(w);
  }
}

static inline void vk_push_img_span(WaylandBackend *w, int *span_count, int inst_idx,
                                    uint32_t tid) {
  if (*span_count >= w->vk_img_spans_cap) {
    int ncap = w->vk_img_spans_cap < 32 ? 32 : w->vk_img_spans_cap * 2;
    VkImgSpan *ns = (VkImgSpan *)realloc(w->vk_img_spans, (size_t)ncap * sizeof(VkImgSpan));
    if (!ns)
      return;
    w->vk_img_spans = ns;
    w->vk_img_spans_cap = ncap;
  }
  w->vk_img_spans[*span_count].inst_idx = inst_idx;
  w->vk_img_spans[*span_count].tid = tid;
  (*span_count)++;
}

static int build_vk_sdf_instances_direct(WaylandBackend *w, const DrawCmd *cmds, int cmd_count,
                                         const uint8_t *text_buf, int text_len,
                                         VkGpuInstance *out_buf, int max_inst, int *out_first_glass,
                                         uint32_t *used_tids, int *out_used_tid_count,
                                         int *out_img_span_count) {
  *out_first_glass = -1;
  *out_used_tid_count = 0;
  *out_img_span_count = 0;
  uint64_t seen_tid[2] = {0, 0};
  uint32_t last_tid = 0;
  int span_count = 0;
  int used_count = 0;

  FClip cstack[16];
  int ctop = 0;
  cstack[0] = (FClip){0.0f, 0.0f, (float)w->phys_w, (float)w->phys_h};
  int count = 0;
  int _aw = 0, _ah = 0;
  font_atlas_pixels(&_aw, &_ah);
  float inv_aw = 1.0f / (float)(_aw > 0 ? _aw : 1);
  float inv_ah = 1.0f / (float)(_ah > 0 ? _ah : 1);

  for (int i = 0; i < cmd_count; i++) {
    const DrawCmd *c = &cmds[i];
    if (c->kind == UI_CMD_CLIP_PUSH) {
      if (ctop + 1 < 16) {
        FClip nc = {c->x, c->y, c->x + c->w, c->y + c->h};
        cstack[ctop + 1] = ui_fclip_intersect(cstack[ctop], nc);
        ctop++;
      }
      continue;
    }
    if (c->kind == UI_CMD_CLIP_POP) {
      if (ctop > 0)
        ctop--;
      continue;
    }
    if (c->kind == UI_CMD_SCROLL_BLIT)
      continue;

    FClip cl = cstack[ctop];
    if (cl.x0 >= cl.x1 || cl.y0 >= cl.y1)
      continue;

    if (c->kind == UI_CMD_RECT) {
      if (count >= max_inst)
        break;
      VkGpuInstance *g = &out_buf[count++];
      g->x = c->x;
      g->y = c->y;
      g->w = c->w;
      g->h = c->h;
      g->cx0 = cl.x0;
      g->cy0 = cl.y0;
      g->cx1 = cl.x1;
      g->cy1 = cl.y1;
      g->p0 = c->radius;
      g->p1 = c->border_w;
      g->p2 = 0.0f;
      g->p3 = 0.0f;
      g->c1_abgr = vk_pack_argb_to_abgr(c->color);
      g->c2_abgr = vk_pack_argb_to_abgr(c->color2 ? c->color2 : c->color);
      g->bc_abgr = vk_pack_argb_to_abgr(c->border_color);
      g->meta = 0u;
    } else if (c->kind == UI_CMD_TEXT_SDF) {
      int off = (int)c->color2;
      int len = (int)c->border_color;
      if (off < 0 || len <= 0 || off + len > text_len)
        continue;
      int fid = (int)roundf(c->h);
      float target_px = c->w > 6.0f ? c->w : 16.0f;
      const ShapedRun *run = font_shape_text_sdf(text_buf + off, len, fid);
      if (!run || run->count <= 0)
        continue;
      float sc = target_px / (float)FONT_SDF_REF_PX;
      float pen_x = c->x;
      float base_y = c->y + run->ascent * sc;
      uint32_t col_abgr = vk_pack_argb_to_abgr(c->color);
      for (int gi = 0; gi < run->count; gi++) {
        const ShapedGlyph *sg = &run->glyphs[gi];
        if (sg->g.bw > 0 && sg->g.bh > 0 && count < max_inst) {
          VkGpuInstance *g = &out_buf[count++];
          g->x = pen_x + (float)(sg->x_off + sg->g.left) * sc;
          g->y = base_y - (float)(sg->y_off + sg->g.top) * sc;
          g->w = (float)sg->g.bw * sc;
          g->h = (float)sg->g.bh * sc;
          g->cx0 = cl.x0;
          g->cy0 = cl.y0;
          g->cx1 = cl.x1;
          g->cy1 = cl.y1;
          g->p0 = (float)sg->g.ax * inv_aw;
          g->p1 = (float)sg->g.ay * inv_ah;
          g->p2 = (float)(sg->g.ax + sg->g.bw) * inv_aw;
          g->p3 = (float)(sg->g.ay + sg->g.bh) * inv_ah;
          g->c1_abgr = col_abgr;
          g->c2_abgr = 0u;
          g->bc_abgr = 0u;
          g->meta = 4u;
        }
        pen_x += (float)sg->x_adv * sc;
      }
    } else if (c->kind == UI_CMD_TEXT) {
      int off = (int)c->color2;
      int len = (int)c->border_color;
      if (off < 0 || len <= 0 || off + len > text_len)
        continue;
      int px = (int)roundf(c->w);
      int fid = (int)roundf(c->h);
      const ShapedRun *run = font_shape_text(text_buf + off, len, fid, px);
      if (!run || run->count <= 0)
        continue;
      float pen_x = roundf(c->x);
      float base_y = roundf(c->y + run->ascent);
      uint32_t col_abgr = vk_pack_argb_to_abgr(c->color);
      for (int gi = 0; gi < run->count; gi++) {
        const ShapedGlyph *sg = &run->glyphs[gi];
        if (sg->g.bw > 0 && sg->g.bh > 0 && count < max_inst) {
          VkGpuInstance *g = &out_buf[count++];
          g->x = pen_x + (float)(sg->x_off + sg->g.left);
          g->y = base_y - (float)(sg->y_off + sg->g.top);
          g->w = (float)sg->g.bw;
          g->h = (float)sg->g.bh;
          g->cx0 = cl.x0;
          g->cy0 = cl.y0;
          g->cx1 = cl.x1;
          g->cy1 = cl.y1;
          g->p0 = (float)sg->g.ax * inv_aw;
          g->p1 = (float)sg->g.ay * inv_ah;
          g->p2 = (float)(sg->g.ax + sg->g.bw) * inv_aw;
          g->p3 = (float)(sg->g.ay + sg->g.bh) * inv_ah;
          g->c1_abgr = col_abgr;
          g->c2_abgr = 0u;
          g->bc_abgr = 0u;
          g->meta = 1u;
        }
        pen_x += (float)sg->x_adv;
      }
    } else if (c->kind == UI_CMD_LINE) {
      if (count >= max_inst)
        break;
      float x0 = c->x, y0 = c->y, x1 = c->w, y1 = c->h;
      float half_w = (c->border_w > 0.25f ? c->border_w : 1.0f) * 0.5f;
      float pad = half_w + 1.5f;
      float bx0 = (x0 < x1 ? x0 : x1) - pad;
      float by0 = (y0 < y1 ? y0 : y1) - pad;
      float bx1 = (x0 > x1 ? x0 : x1) + pad;
      float by1 = (y0 > y1 ? y0 : y1) + pad;
      uint32_t hw_bits = 0u;
      memcpy(&hw_bits, &half_w, 4);
      VkGpuInstance *g = &out_buf[count++];
      g->x = bx0;
      g->y = by0;
      g->w = bx1 - bx0;
      g->h = by1 - by0;
      g->cx0 = cl.x0;
      g->cy0 = cl.y0;
      g->cx1 = cl.x1;
      g->cy1 = cl.y1;
      g->p0 = x0 - bx0;
      g->p1 = y0 - by0;
      g->p2 = x1 - bx0;
      g->p3 = y1 - by0;
      g->c1_abgr = vk_pack_argb_to_abgr(c->color);
      g->c2_abgr = 0u;
      g->bc_abgr = hw_bits;
      g->meta = 3u;
    } else if (c->kind == UI_CMD_IMAGE) {
      uint32_t tid = c->color2;
      if (tid == 0 || tid >= UI_MAX_TEXTURES || !ui_texture_get(tid))
        continue;
      if (count >= max_inst)
        break;
      if (tid != last_tid) {
        vk_push_img_span(w, &span_count, count, tid);
        last_tid = tid;
      }
      uint64_t bit = 1ULL << (tid & 63u);
      uint32_t word = tid >> 6;
      if (word < 2u && !(seen_tid[word] & bit) && used_count < 64) {
        seen_tid[word] |= bit;
        used_tids[used_count++] = tid;
      }
      uint32_t tint = c->color ? c->color : 0xFFFFFFFFu;
      VkGpuInstance *g = &out_buf[count++];
      g->x = c->x;
      g->y = c->y;
      g->w = c->w;
      g->h = c->h;
      g->cx0 = cl.x0;
      g->cy0 = cl.y0;
      g->cx1 = cl.x1;
      g->cy1 = cl.y1;
      g->p0 = c->radius;
      g->p1 = 0.0f;
      g->p2 = 0.0f;
      g->p3 = 0.0f;
      g->c1_abgr = vk_pack_argb_to_abgr(tint);
      g->c2_abgr = 0u;
      g->bc_abgr = 0u;
      g->meta = 2u | ((tid & 0xFFu) << 4);
    } else if (c->kind == UI_CMD_SHADOW) {
      if (count >= max_inst)
        break;
      float blur = c->border_w > 1.0f ? c->border_w : 1.0f;
      float pad = ceilf(blur * 1.65f);
      VkGpuInstance *g = &out_buf[count++];
      g->x = c->x - pad;
      g->y = c->y - pad;
      g->w = c->w + pad * 2.0f;
      g->h = c->h + pad * 2.0f;
      g->cx0 = cl.x0;
      g->cy0 = cl.y0;
      g->cx1 = cl.x1;
      g->cy1 = cl.y1;
      g->p0 = c->w * 0.5f;
      g->p1 = c->h * 0.5f;
      g->p2 = blur;
      g->p3 = c->radius;
      g->c1_abgr = vk_pack_argb_to_abgr(c->color);
      g->c2_abgr = 0u;
      g->bc_abgr = 0u;
      g->meta = 5u;
    } else if (c->kind == UI_CMD_GLASS) {
      if (count >= max_inst)
        break;
      if (*out_first_glass < 0)
        *out_first_glass = count;
      VkGpuInstance *g = &out_buf[count++];
      g->x = c->x;
      g->y = c->y;
      g->w = c->w;
      g->h = c->h;
      g->cx0 = cl.x0;
      g->cy0 = cl.y0;
      g->cx1 = cl.x1;
      g->cy1 = cl.y1;
      g->p0 = c->radius;
      g->p1 = c->border_w;
      g->p2 = 0.0f;
      g->p3 = 0.0f;
      g->c1_abgr = vk_pack_argb_to_abgr(c->color);
      g->c2_abgr = vk_pack_argb_to_abgr(c->color2 ? c->color2 : 0x38FFFFFFu);
      g->bc_abgr = vk_pack_argb_to_abgr(c->border_color);
      g->meta = 6u;
    }
  }
  *out_used_tid_count = used_count;
  *out_img_span_count = span_count;
  return count;
}

void wayland_backend_render(WaylandBackend *w, const DrawCmd *cmds, int cmd_count,
                            const uint8_t *text_buf, int text_len, UIFrameStats *out_stats) {
  wayland_apply_pending_resize(w);
  if (w->use_vk) {
    if (vk_wl_has_sdf_pipeline(w->vk) && w->using_ft_atlas) {
      double tr0 = wl_now_ms();
      /* Pass 0: compact hash over DrawCmd[] + text_buf + active texture versions before glyph
       * expansion */
      uint64_t h = 14695981039346656037ULL;
      h = ui_fnv1a_u32(h, (uint32_t)w->phys_w);
      h = ui_fnv1a_u32(h, (uint32_t)w->phys_h);
      h = ui_fnv1a_u32(h, (uint32_t)cmd_count);
      h = ui_fnv1a_u32(h, (uint32_t)text_len);
      int max_inst = 0;
      for (int i = 0; i < cmd_count; i++) {
        const DrawCmd *c = &cmds[i];
        uint32_t words[10];
        memcpy(words, c, sizeof(words));
        for (int wi = 0; wi < 10; wi++)
          h = ui_fnv1a_u32(h, words[wi]);
        if (c->kind == UI_CMD_TEXT || c->kind == UI_CMD_TEXT_SDF) {
          int len = (int)c->border_color;
          if (len > 0)
            max_inst += len;
        } else if (c->kind == UI_CMD_IMAGE) {
          const UITexture *tex = ui_texture_get(c->color2);
          h = ui_fnv1a_u32(h, tex ? tex->version : 0u);
          h = ui_fnv1a_u32(h, tex ? (uint32_t)tex->w : 0u);
          h = ui_fnv1a_u32(h, tex ? (uint32_t)tex->h : 0u);
          max_inst++;
        } else if (c->kind != UI_CMD_CLIP_PUSH && c->kind != UI_CMD_CLIP_POP &&
                   c->kind != UI_CMD_SCROLL_BLIT) {
          max_inst++;
        }
      }
      for (int ti = 0; ti + 4 <= text_len; ti += 4) {
        uint32_t tw;
        memcpy(&tw, text_buf + ti, 4);
        h = ui_fnv1a_u32(h, tw);
      }
      for (int ti = text_len & ~3; ti < text_len; ti++) {
        h = (h ^ (uint64_t)text_buf[ti]) * 1099511628211ULL;
      }

      if (!w->first_frame && w->vsync && h == w->prev_vk_hash &&
          cmd_count == w->prev_vk_cmd_count && text_len == w->prev_vk_text_len) {
        double tr1 = wl_now_ms();
        memset(out_stats, 0, sizeof(*out_stats));
        out_stats->render_ms = tr1 - tr0;
        out_stats->present_ms = 0.0;
        out_stats->dirty_tiles = 0;
        out_stats->total_tiles = 0;
        return;
      }
      w->prev_vk_hash = h;
      w->prev_vk_cmd_count = cmd_count;
      w->prev_vk_text_len = text_len;

      double th1 = wl_now_ms();
      uint32_t vk_slot = 0, vk_img_idx = 0;
      VkGpuInstance *out_buf =
          vk_wl_begin_sdf_frame(w->vk, max_inst, w->phys_w, w->phys_h, &vk_slot, &vk_img_idx);
      double ta1 = wl_now_ms();
      if (out_buf) {
        int first_glass = -1;
        uint32_t used_tids[64];
        int used_tid_count = 0;
        int img_span_count = 0;
        int count = build_vk_sdf_instances_direct(w, cmds, cmd_count, text_buf, text_len, out_buf,
                                                  max_inst, &first_glass, used_tids,
                                                  &used_tid_count, &img_span_count);
        double tr1 = wl_now_ms();
        int _aw = 0, _ah = 0, _ady0 = 0, _ady1 = 0;
        const uint8_t *_apx = font_atlas_pixels(&_aw, &_ah);
        font_atlas_dirty_rows(&_ady0, &_ady1);
        int drawn = count;
        if (vk_wl_submit_sdf_frame(w->vk, vk_slot, vk_img_idx, count, first_glass, w->vk_img_spans,
                                   img_span_count, used_tids, used_tid_count, _apx, _aw, _ah, _ady0,
                                   _ady1, (uint64_t)font_atlas_version(), &drawn)) {
          double tp1 = wl_now_ms();
          memset(out_stats, 0, sizeof(*out_stats));
          out_stats->render_ms = (th1 - tr0) + (tr1 - ta1);
          out_stats->present_ms = (ta1 - th1) + (tp1 - tr1);
          out_stats->dirty_tiles = drawn;
          out_stats->total_tiles = count;
          out_stats->dirty_x = 0;
          out_stats->dirty_y = 0;
          out_stats->dirty_w = w->phys_w;
          out_stats->dirty_h = w->phys_h;
          w->first_frame = 0;
          return;
        }
      }
    }
    if (!w->cpu)
      w->cpu = cpu_renderer_create(w->phys_w, w->phys_h, 4);
    if (!w->cpu)
      return;
    cpu_renderer_render(w->cpu, cmds, cmd_count, text_buf, text_len, out_stats);
    double tp0 = wl_now_ms();
    int has_damage = (out_stats->dirty_w > 0 && out_stats->dirty_h > 0);
    if (has_damage || w->first_frame) {
      request_frame_callback(w);
      int stride_px = 0;
      const uint32_t *src = cpu_renderer_pixels(w->cpu, &stride_px);
      vk_wl_present_xrgb_dirty(w->vk, src, stride_px, w->phys_w, w->phys_h, out_stats->dirty_x,
                               out_stats->dirty_y, out_stats->dirty_w, out_stats->dirty_h);
      w->first_frame = 0;
    }
    out_stats->present_ms = wl_now_ms() - tp0;
    return;
  }
  if (!w->use_egl) {
    cpu_renderer_render(w->cpu, cmds, cmd_count, text_buf, text_len, out_stats);
    double tp0 = wl_now_ms();
    int has_damage = (out_stats->dirty_w > 0 && out_stats->dirty_h > 0);
    if (has_damage || w->first_frame) {
      int bi = w->buf_busy[0] ? (w->buf_busy[1] ? 0 : 1) : 0;
      size_t one_buf = (size_t)w->shm_stride_bytes * (size_t)w->phys_h;
      uint8_t *dst = w->shm_map + (size_t)bi * one_buf;
      int stride_px = 0;
      const uint32_t *src = cpu_renderer_pixels(w->cpu, &stride_px);

      int dx = out_stats->dirty_x;
      int dy = out_stats->dirty_y;
      int dw = out_stats->dirty_w;
      int dh = out_stats->dirty_h;

      /* Union this frame's dirty rect into both SHM buffers so neither goes stale. */
      if (has_damage) {
        int rx0 = dx, ry0 = dy, rx1 = dx + dw, ry1 = dy + dh;
        if (rx0 < 0)
          rx0 = 0;
        if (ry0 < 0)
          ry0 = 0;
        if (rx1 > w->phys_w)
          rx1 = w->phys_w;
        if (ry1 > w->phys_h)
          ry1 = w->phys_h;
        if (rx1 > rx0 && ry1 > ry0) {
          for (int k = 0; k < 2; k++) {
            if (!w->buf_has_dirty[k]) {
              w->buf_dx0[k] = rx0;
              w->buf_dy0[k] = ry0;
              w->buf_dx1[k] = rx1;
              w->buf_dy1[k] = ry1;
              w->buf_has_dirty[k] = 1;
            } else {
              if (rx0 < w->buf_dx0[k])
                w->buf_dx0[k] = rx0;
              if (ry0 < w->buf_dy0[k])
                w->buf_dy0[k] = ry0;
              if (rx1 > w->buf_dx1[k])
                w->buf_dx1[k] = rx1;
              if (ry1 > w->buf_dy1[k])
                w->buf_dy1[k] = ry1;
            }
          }
        }
      }

      int dmg_x = 0, dmg_y = 0, dmg_w = w->phys_w, dmg_h = w->phys_h;
      int full_dmg = 0;
      if (!w->buf_init[bi] || w->first_frame) {
        memcpy(dst, src, one_buf);
        w->buf_init[bi] = 1;
        w->buf_has_dirty[bi] = 0;
        full_dmg = 1;
      } else if (w->buf_has_dirty[bi]) {
        dmg_x = w->buf_dx0[bi];
        dmg_y = w->buf_dy0[bi];
        dmg_w = w->buf_dx1[bi] - dmg_x;
        dmg_h = w->buf_dy1[bi] - dmg_y;
        copy_dirty_rect(dst, w->shm_stride_bytes, src, stride_px, dmg_x, dmg_y, dmg_w, dmg_h);
        w->buf_has_dirty[bi] = 0;
      }

      uint32_t sv = w->wl_proxy_get_version(w->surface);
      w->wl_proxy_marshal_flags(w->surface, 1, NULL, sv, 0, w->wl_buf[bi], 0, 0);
      if (!full_dmg && sv >= 4 && dmg_w > 0 && dmg_h > 0) {
        w->wl_proxy_marshal_flags(w->surface, 9, NULL, sv, 0, dmg_x, dmg_y, dmg_w, dmg_h);
      } else {
        w->wl_proxy_marshal_flags(w->surface, 2, NULL, sv, 0, 0, 0, w->width, w->height);
      }
      request_frame_callback(w);
      w->wl_proxy_marshal_flags(w->surface, 6, NULL, sv, 0);
      w->wl_display_flush(w->display);
      w->buf_busy[bi] = 1;
      w->first_frame = 0;
    }
    out_stats->present_ms = wl_now_ms() - tp0;
    return;
  }
  wayland_render_egl(w, cmds, cmd_count, text_buf, text_len, out_stats);
}

void wayland_window_resize(WaylandBackend *w, int edges) {
  if (!w || !w->xdg_toplevel || !w->seat || edges <= 0 || !w->st.resizable)
    return;
  w->wl_proxy_marshal_flags(w->xdg_toplevel, 6 /* resize */, NULL, 1, 0, w->seat, w->last_serial,
                            (uint32_t)edges);
  w->mouse_down = 0;
  w->wl_display_flush(w->display);
}

void wayland_set_cursor(WaylandBackend *w, int cursor_shape) {
  if (!w || !w->cursor_mgr || !w->pointer || w->ptr_enter_serial == 0)
    return;
  if (cursor_shape == w->last_cursor)
    return;
  if (!w->cursor_dev) {
    w->cursor_dev = w->wl_proxy_marshal_flags(w->cursor_mgr, 1 /* get_pointer */,
                                              &wp_cursor_shape_dev_iface, 1, 0, NULL, w->pointer);
    if (!w->cursor_dev)
      return;
  }
  uint32_t wl_shape = 1u; /* default */
  switch (cursor_shape) {
  case UI_CURSOR_POINTER:
    wl_shape = 4u;
    break;
  case UI_CURSOR_TEXT:
    wl_shape = 9u;
    break;
  case UI_CURSOR_EW_RESIZE:
    wl_shape = 26u;
    break;
  case UI_CURSOR_NS_RESIZE:
    wl_shape = 27u;
    break;
  case UI_CURSOR_NESW_RESIZE:
    wl_shape = 28u;
    break;
  case UI_CURSOR_NWSE_RESIZE:
    wl_shape = 29u;
    break;
  default:
    wl_shape = 1u;
    break;
  }
  w->wl_proxy_marshal_flags(w->cursor_dev, 1 /* set_shape */, NULL, 1, 0, w->ptr_enter_serial,
                            wl_shape);
  w->wl_display_flush(w->display);
  w->last_cursor = cursor_shape;
}

void wayland_window_action(WaylandBackend *w, int action) {
  if (!w)
    return;
  if (action == UI_WIN_CLOSE) {
    w->should_close = 1;
    return;
  }
  if (!w->xdg_toplevel)
    return;
  if (action == UI_WIN_MOVE && w->seat) {
    w->wl_proxy_marshal_flags(w->xdg_toplevel, 5 /* move */, NULL, 1, 0, w->seat, w->last_serial);
    w->mouse_down = 0;
    w->wl_display_flush(w->display);
  } else if (action == UI_WIN_MINIMIZE) {
    w->wl_proxy_marshal_flags(w->xdg_toplevel, 13 /* set_minimized */, NULL, 1, 0);
    w->wl_display_flush(w->display);
  } else if (action == UI_WIN_TOGGLE_MAX) {
    if (!w->st.resizable)
      return;
    wl_state_save_normal_if_unconstrained(&w->st);
    uint32_t op = w->st.is_maximized ? 10u /* unset_maximized */ : 9u /* set_maximized */;
    w->wl_proxy_marshal_flags(w->xdg_toplevel, op, NULL, 1, 0);
    w->wl_display_flush(w->display);
  }
}

void wayland_set_min_size(WaylandBackend *w, int min_w, int min_h) {
  if (!w)
    return;
  wl_state_set_min_size(&w->st, min_w, min_h);
  if (w->xdg_toplevel) {
    w->wl_proxy_marshal_flags(w->xdg_toplevel, 8 /* set_min_size */, NULL, 1, 0,
                              (int32_t)w->st.min_w, (int32_t)w->st.min_h);
    if (w->surface) {
      w->wl_proxy_marshal_flags(w->surface, 6 /* commit */, NULL,
                                w->wl_proxy_get_version(w->surface), 0);
    }
    if (w->display && w->wl_display_flush)
      w->wl_display_flush(w->display);
  }
}

void wayland_set_max_size(WaylandBackend *w, int max_w, int max_h) {
  if (!w)
    return;
  wl_state_set_max_size(&w->st, max_w, max_h);
  if (w->xdg_toplevel) {
    w->wl_proxy_marshal_flags(w->xdg_toplevel, 7 /* set_max_size */, NULL, 1, 0,
                              (int32_t)w->st.max_w, (int32_t)w->st.max_h);
    if (w->surface) {
      w->wl_proxy_marshal_flags(w->surface, 6 /* commit */, NULL,
                                w->wl_proxy_get_version(w->surface), 0);
    }
    if (w->display && w->wl_display_flush)
      w->wl_display_flush(w->display);
  }
}

void wayland_set_resizable(WaylandBackend *w, int resizable) {
  if (!w)
    return;
  int was_maximized = w->st.is_maximized;
  wl_state_set_resizable(&w->st, resizable);
  if (w->xdg_toplevel) {
    if (!w->st.resizable && was_maximized) {
      w->wl_proxy_marshal_flags(w->xdg_toplevel, 10 /* unset_maximized */, NULL, 1, 0);
      w->is_maximized = 0;
    }
    w->wl_proxy_marshal_flags(w->xdg_toplevel, 8 /* set_min_size */, NULL, 1, 0,
                              (int32_t)w->st.min_w, (int32_t)w->st.min_h);
    w->wl_proxy_marshal_flags(w->xdg_toplevel, 7 /* set_max_size */, NULL, 1, 0,
                              (int32_t)w->st.max_w, (int32_t)w->st.max_h);
    if (w->surface) {
      w->wl_proxy_marshal_flags(w->surface, 6 /* commit */, NULL,
                                w->wl_proxy_get_version(w->surface), 0);
    }
    if (w->display && w->wl_display_flush)
      w->wl_display_flush(w->display);
  }
}

const char *wayland_backend_detail(WaylandBackend *w) { return w ? w->detail : ""; }
int wayland_backend_save_ppm(WaylandBackend *w, const char *path) {
  return (w && w->cpu) ? cpu_renderer_save_ppm(w->cpu, path) : -1;
}

void wayland_backend_set_vsync(WaylandBackend *w, int vsync) {
  if (!w)
    return;
  int nv = vsync ? 1 : 0;
  if (w->vsync == nv)
    return;
  w->vsync = nv;
  if (w->use_vk && w->vk) {
    vk_wl_set_vsync(w->vk, nv);
    w->first_frame = 1;
    w->prev_inst_count = 0;
  } else if (w->use_egl && w->egl_dpy && w->p_eglSwapInterval) {
    /* EGL frames are paced via wl_surface frame callbacks; keep swap interval 0. */
    w->p_eglSwapInterval(w->egl_dpy, 0);
  }
}

int wayland_backend_frame_ready(WaylandBackend *w) {
  if (!w || !w->vsync || w->use_vk)
    return 1;
  return w->frame_pending == 0;
}

void wayland_backend_wait(WaylandBackend *w, int timeout_ms) {
  if (!w || !w->display)
    return;
  while (w->wl_display_prepare_read(w->display) != 0) {
    if (errno != EAGAIN)
      return;
    if (w->wl_display_dispatch_pending(w->display) < 0)
      return;
  }
  int want_write = 0;
  while (w->wl_display_flush(w->display) == -1) {
    if (errno == EAGAIN) {
      want_write = 1;
      break;
    }
    w->wl_display_cancel_read(w->display);
    return;
  }
  struct pollfd pfd = {
      .fd = w->wl_display_get_fd(w->display),
      .events = (short)(POLLIN | (want_write ? POLLOUT : 0)),
  };
  int pret = poll(&pfd, 1, timeout_ms);
  if (pret > 0 && (pfd.revents & POLLIN)) {
    w->wl_display_read_events(w->display);
  } else {
    w->wl_display_cancel_read(w->display);
  }
  w->wl_display_dispatch_pending(w->display);
}

/* Native Wayland xdg_popup (OS popover extending outside main window) */
static void on_popup_xdg_surf_cfg(void *data, struct wl_proxy *xsurf, uint32_t serial) {
  WaylandBackend *w = (WaylandBackend *)data;
  w->wl_proxy_marshal_flags(xsurf, 4 /* ack_configure */, NULL, 1, 0, serial);
  w->popup_configured = 1;
}
static void (*popup_xdg_surf_listener[])(void) = {(void (*)(void))on_popup_xdg_surf_cfg};

static int wayland_popup_alloc_buf(WaylandBackend *w, int pw, int ph) {
  if (w->popup_buf) {
    w->wl_proxy_marshal_flags(w->popup_buf, 0 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->popup_buf = NULL;
  }
  if (w->popup_pool) {
    w->wl_proxy_marshal_flags(w->popup_pool, 1 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->popup_pool = NULL;
  }
  if (w->popup_shm_data) {
    munmap(w->popup_shm_data, w->popup_shm_size);
    w->popup_shm_data = NULL;
    w->popup_shm_size = 0;
  }
  size_t sz = (size_t)pw * (size_t)ph * 4u;
  int fd = (int)syscall(SYS_memfd_create, "ui_engine_popup_shm", 0);
  if (fd >= 0 && ftruncate(fd, (off_t)sz) != 0) {
    close(fd);
    fd = -1;
  }
  if (fd < 0)
    return 0;
  w->popup_shm_data = (uint32_t *)mmap(NULL, sz, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
  if (w->popup_shm_data == MAP_FAILED) {
    w->popup_shm_data = NULL;
    close(fd);
    return 0;
  }
  w->popup_shm_size = sz;
  w->popup_pool = w->wl_proxy_marshal_flags(w->shm, 0 /* create_pool */, w->iface_shm_pool, 1, 0,
                                            NULL, fd, (int32_t)sz);
  close(fd);
  if (!w->popup_pool)
    return 0;
  w->popup_buf = w->wl_proxy_marshal_flags(w->popup_pool, 0 /* create_buffer */, w->iface_buffer, 1,
                                           0, NULL, (int32_t)0, (int32_t)pw, (int32_t)ph,
                                           (int32_t)(pw * 4), (uint32_t)WL_SHM_FORMAT_XRGB8888);
  if (!w->popup_buf)
    return 0;
  if (!w->popup_cpu) {
    w->popup_cpu = cpu_renderer_create(pw, ph, 1);
  } else {
    cpu_renderer_resize(w->popup_cpu, pw, ph);
    cpu_renderer_invalidate(w->popup_cpu);
  }
  if (!w->popup_cpu)
    return 0;
  w->popup_buf_w = pw;
  w->popup_buf_h = ph;
  return 1;
}

static void on_popup_configure(void *data, struct wl_proxy *p, int32_t x, int32_t y, int32_t pw,
                               int32_t ph) {
  (void)p;
  (void)x;
  (void)y;
  WaylandBackend *w = (WaylandBackend *)data;
  if (pw > 0 && ph > 0 && pw <= 4096 && ph <= 4096) {
    w->popup_w = pw;
    w->popup_h = ph;
  }
}
static void on_popup_done(void *data, struct wl_proxy *p) {
  (void)p;
  WaylandBackend *w = (WaylandBackend *)data;
  w->popup_open = 0;
}
static void (*popup_xdg_popup_listener[])(void) = {
    (void (*)(void))on_popup_configure,
    (void (*)(void))on_popup_done,
};

void wayland_popup_close(WaylandBackend *w) {
  if (!w)
    return;
  w->popup_open = 0;
  w->popup_pointer_inside = 0;
  w->popup_configured = 0;
  if (w->popup_xdg_popup) {
    w->wl_proxy_marshal_flags(w->popup_xdg_popup, 0 /* destroy */, NULL, 1,
                              WL_MARSHAL_FLAG_DESTROY);
    w->popup_xdg_popup = NULL;
  }
  if (w->popup_xdg_surface) {
    w->wl_proxy_marshal_flags(w->popup_xdg_surface, 0 /* destroy */, NULL, 1,
                              WL_MARSHAL_FLAG_DESTROY);
    w->popup_xdg_surface = NULL;
  }
  if (w->popup_surface) {
    w->wl_proxy_marshal_flags(w->popup_surface, 0 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->popup_surface = NULL;
  }
  if (w->popup_buf) {
    w->wl_proxy_marshal_flags(w->popup_buf, 0 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->popup_buf = NULL;
  }
  if (w->popup_pool) {
    w->wl_proxy_marshal_flags(w->popup_pool, 1 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->popup_pool = NULL;
  }
  if (w->popup_shm_data) {
    munmap(w->popup_shm_data, w->popup_shm_size);
    w->popup_shm_data = NULL;
    w->popup_shm_size = 0;
  }
  if (w->popup_cpu) {
    cpu_renderer_destroy(w->popup_cpu);
    w->popup_cpu = NULL;
  }
  w->popup_buf_w = 0;
  w->popup_buf_h = 0;
  if (w->display && w->wl_display_flush)
    w->wl_display_flush(w->display);
}

int wayland_popup_open(WaylandBackend *w, int ax, int ay, int aw, int ah, int pw, int ph) {
  if (!w || !w->compositor || !w->xdg_wm_base || !w->xdg_surface || !w->shm || !w->iface_surface ||
      !w->iface_shm_pool || !w->iface_buffer)
    return 0;
  if (ax < 0)
    ax = 0;
  if (ay < 0)
    ay = 0;
  if (w->width > 0 && ax >= w->width)
    ax = w->width - 1;
  if (w->height > 0 && ay >= w->height)
    ay = w->height - 1;
  wayland_popup_close(w);
  if (pw < 32)
    pw = 32;
  if (ph < 32)
    ph = 32;
  if (aw < 1)
    aw = 1;
  if (ah < 1)
    ah = 1;

  struct wl_proxy *pos = w->wl_proxy_marshal_flags(w->xdg_wm_base, 1 /* create_positioner */,
                                                   &xdg_positioner_iface, 1, 0, NULL);
  if (!pos)
    return 0;

  w->wl_proxy_marshal_flags(pos, 1 /* set_size */, NULL, 1, 0, (int32_t)pw, (int32_t)ph);
  w->wl_proxy_marshal_flags(pos, 2 /* set_anchor_rect */, NULL, 1, 0, (int32_t)ax, (int32_t)ay,
                            (int32_t)aw, (int32_t)ah);
  w->wl_proxy_marshal_flags(pos, 3 /* set_anchor */, NULL, 1, 0, (uint32_t)6 /* bottom_left */);
  w->wl_proxy_marshal_flags(pos, 4 /* set_gravity */, NULL, 1, 0, (uint32_t)8 /* bottom_right */);
  w->wl_proxy_marshal_flags(pos, 5 /* set_constraint_adjustment */, NULL, 1, 0,
                            (uint32_t)15 /* slide+flip */);

  w->popup_surface =
      w->wl_proxy_marshal_flags(w->compositor, 0 /* create_surface */, w->iface_surface,
                                w->wl_proxy_get_version(w->compositor), 0, NULL);
  if (!w->popup_surface) {
    w->wl_proxy_marshal_flags(pos, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    return 0;
  }
  w->popup_xdg_surface = w->wl_proxy_marshal_flags(
      w->xdg_wm_base, 2 /* get_xdg_surface */, &xdg_surface_iface, 1, 0, NULL, w->popup_surface);
  if (!w->popup_xdg_surface) {
    w->wl_proxy_marshal_flags(pos, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    wayland_popup_close(w);
    return 0;
  }
  w->wl_proxy_add_listener(w->popup_xdg_surface, popup_xdg_surf_listener, w);

  w->popup_xdg_popup = w->wl_proxy_marshal_flags(w->popup_xdg_surface, 2 /* get_popup */,
                                                 &xdg_popup_iface, 1, 0, NULL, w->xdg_surface, pos);
  if (!w->popup_xdg_popup) {
    w->wl_proxy_marshal_flags(pos, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    wayland_popup_close(w);
    return 0;
  }
  w->wl_proxy_add_listener(w->popup_xdg_popup, popup_xdg_popup_listener, w);

  w->wl_proxy_marshal_flags(pos, 0 /* destroy */, NULL, 1, WL_MARSHAL_FLAG_DESTROY);

  if (w->seat && w->last_serial) {
    w->wl_proxy_marshal_flags(w->popup_xdg_popup, 1 /* grab */, NULL, 1, 0, w->seat,
                              w->last_serial);
  }

  w->popup_w = pw;
  w->popup_h = ph;
  w->popup_open = 1;
  w->popup_configured = 0;
  w->popup_down = 0;
  w->popup_clicked = 0;

  if (!wayland_popup_alloc_buf(w, pw, ph)) {
    wayland_popup_close(w);
    return 0;
  }

  w->wl_proxy_marshal_flags(w->popup_surface, 6 /* commit */, NULL, 1, 0);
  w->wl_display_roundtrip(w->display);
  if (!w->popup_open) {
    wayland_popup_close(w);
    return 0;
  }
  return 1;
}

int wayland_popup_is_open(WaylandBackend *w) { return (w && w->popup_open) ? 1 : 0; }

void wayland_popup_poll(WaylandBackend *w, UIInputState *out) {
  if (!w || !out)
    return;
  memset(out, 0, sizeof(*out));
  out->mouse_x = w->popup_mx;
  out->mouse_y = w->popup_my;
  out->mouse_down = w->popup_down;
  out->clicked = w->popup_clicked;
  out->width = w->popup_w;
  out->height = w->popup_h;
  out->scale = 1.0f;
  out->should_close = !w->popup_open;
  w->popup_clicked = 0;
}

void wayland_popup_render(WaylandBackend *w, const DrawCmd *cmds, int cmd_count,
                          const uint8_t *text_buf, int text_len) {
  if (!w || !w->popup_open || !w->popup_surface)
    return;
  if (w->popup_w != w->popup_buf_w || w->popup_h != w->popup_buf_h) {
    if (!wayland_popup_alloc_buf(w, w->popup_w, w->popup_h)) {
      wayland_popup_close(w);
      return;
    }
  }
  if (!w->popup_cpu || !w->popup_shm_data || !w->popup_buf)
    return;
  UIFrameStats dummy;
  cpu_renderer_render(w->popup_cpu, cmds, cmd_count, text_buf, text_len, &dummy);
  int stride = 0;
  uint32_t *px = cpu_renderer_pixels(w->popup_cpu, &stride);
  if (px && stride >= w->popup_w) {
    for (int y = 0; y < w->popup_h; y++) {
      memcpy(w->popup_shm_data + (size_t)y * (size_t)w->popup_w, px + (size_t)y * (size_t)stride,
             (size_t)w->popup_w * 4u);
    }
  }
  w->wl_proxy_marshal_flags(w->popup_surface, 1 /* attach */, NULL, 1, 0, w->popup_buf, (int32_t)0,
                            (int32_t)0);
  w->wl_proxy_marshal_flags(w->popup_surface, 2 /* damage */, NULL, 1, 0, (int32_t)0, (int32_t)0,
                            (int32_t)w->popup_w, (int32_t)w->popup_h);
  w->wl_proxy_marshal_flags(w->popup_surface, 6 /* commit */, NULL, 1, 0);
  w->wl_display_flush(w->display);
}

void wayland_ime_set_active(WaylandBackend *w, int active, int x, int y, int width, int height) {
  if (!w || !w->text_input_mgr || !w->seat)
    return;
  if (!w->text_input) {
    w->text_input = w->wl_proxy_marshal_flags(w->text_input_mgr, 1 /* get_text_input */,
                                              &zwp_text_input_v3_iface, 1, 0, NULL, w->seat);
    if (w->text_input) {
      w->wl_proxy_add_listener(w->text_input, text_input_listener, w);
    }
  }
  if (!w->text_input)
    return;
  if (active == w->ime_active &&
      (!active || (x == w->ime_x && y == w->ime_y && width == w->ime_w && height == w->ime_h))) {
    return;
  }
  w->ime_active = active;
  w->ime_x = x;
  w->ime_y = y;
  w->ime_w = width;
  w->ime_h = height;
  if (active) {
    w->wl_proxy_marshal_flags(w->text_input, 1 /* enable */, NULL, 1, 0);
    w->wl_proxy_marshal_flags(w->text_input, 6 /* set_cursor_rectangle */, NULL, 1, 0, (int32_t)x,
                              (int32_t)y, (int32_t)(width > 0 ? width : 1),
                              (int32_t)(height > 0 ? height : 16));
    w->wl_proxy_marshal_flags(w->text_input, 7 /* commit */, NULL, 1, 0);
  } else {
    w->wl_proxy_marshal_flags(w->text_input, 2 /* disable */, NULL, 1, 0);
    w->wl_proxy_marshal_flags(w->text_input, 7 /* commit */, NULL, 1, 0);
  }
  if (w->display && w->wl_display_flush)
    w->wl_display_flush(w->display);
}

void wayland_set_app_id(WaylandBackend *w, const char *app_id) {
  if (!w || !w->xdg_toplevel || !app_id || !app_id[0])
    return;
  w->wl_proxy_marshal_flags(w->xdg_toplevel, 3 /* set_app_id */, NULL, 1, 0, app_id);
  if (w->display && w->wl_display_flush)
    w->wl_display_flush(w->display);
}

void wayland_set_window_title(WaylandBackend *w, const char *title) {
  if (!w || !w->xdg_toplevel || !title || !title[0])
    return;
  w->wl_proxy_marshal_flags(w->xdg_toplevel, 2 /* set_title */, NULL, 1, 0, title);
  if (w->display && w->wl_display_flush)
    w->wl_display_flush(w->display);
}

void wayland_set_window_icon(WaylandBackend *w, int width, int height, const uint8_t *rgba) {
  if (!w || !w->icon_mgr || !w->xdg_toplevel || !w->shm || !rgba || width <= 0 || height <= 0)
    return;
  if (width > 256 || height > 256)
    return;
  if (!w->iface_shm_pool || !w->iface_buffer)
    return;

  size_t sz = (size_t)width * (size_t)height * 4;
  int fd = (int)syscall(SYS_memfd_create, "tiven_icon_shm", 0);
  if (fd < 0)
    return;
  if (ftruncate(fd, (off_t)sz) != 0) {
    close(fd);
    return;
  }
  uint8_t *map = (uint8_t *)mmap(NULL, sz, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
  if (map == MAP_FAILED) {
    close(fd);
    return;
  }
  /* Wayland WL_SHM_FORMAT_ARGB8888 little-endian bytes: B, G, R, A (premultiplied) */
  for (int i = 0; i < width * height; i++) {
    uint32_t r = rgba[i * 4 + 0];
    uint32_t g = rgba[i * 4 + 1];
    uint32_t b = rgba[i * 4 + 2];
    uint32_t a = rgba[i * 4 + 3];
    map[i * 4 + 0] = (uint8_t)((b * a + 127) / 255);
    map[i * 4 + 1] = (uint8_t)((g * a + 127) / 255);
    map[i * 4 + 2] = (uint8_t)((r * a + 127) / 255);
    map[i * 4 + 3] = (uint8_t)a;
  }
  munmap(map, sz);

  if (w->toplevel_icon) {
    w->wl_proxy_marshal_flags(w->toplevel_icon, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->toplevel_icon = NULL;
  }
  if (w->icon_buf) {
    w->wl_proxy_marshal_flags(w->icon_buf, 0, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->icon_buf = NULL;
  }
  if (w->icon_pool) {
    w->wl_proxy_marshal_flags(w->icon_pool, 1, NULL, 1, WL_MARSHAL_FLAG_DESTROY);
    w->icon_pool = NULL;
  }
  if (w->icon_fd > 0) {
    close(w->icon_fd);
    w->icon_fd = 0;
  }

  w->icon_fd = fd;
  w->icon_pool = w->wl_proxy_marshal_flags(w->shm, 0 /* create_pool */, w->iface_shm_pool, 1, 0,
                                           NULL, fd, (int32_t)sz);
  if (!w->icon_pool) {
    close(fd);
    w->icon_fd = 0;
    return;
  }
  w->icon_buf = w->wl_proxy_marshal_flags(w->icon_pool, 0 /* create_buffer */, w->iface_buffer, 1,
                                          0, NULL, (int32_t)0, (int32_t)width, (int32_t)height,
                                          (int32_t)(width * 4), (uint32_t)0 /* ARGB8888 */);
  if (!w->icon_buf)
    return;
  w->toplevel_icon = w->wl_proxy_marshal_flags(w->icon_mgr, 1 /* create_icon */,
                                               &xdg_toplevel_icon_iface, 1, 0, NULL);
  if (!w->toplevel_icon)
    return;
  w->wl_proxy_marshal_flags(w->toplevel_icon, 2 /* add_buffer */, NULL, 1, 0, w->icon_buf,
                            (int32_t)1);
  w->wl_proxy_marshal_flags(w->icon_mgr, 2 /* set_icon */, NULL, 1, 0, w->xdg_toplevel,
                            w->toplevel_icon);
  if (w->display && w->wl_display_flush)
    w->wl_display_flush(w->display);
}
