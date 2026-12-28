/* Vulkan 1.0 frame submission: XRGB dirty blit, SDF frame begin/emit/submit. */
int vk_wl_present_xrgb_dirty(VkWaylandCtx *vk, const uint32_t *pixels, int stride_px, int width,
                             int height, int dirty_x, int dirty_y, int dirty_w, int dirty_h) {
  uint32_t max_in_flight = (vk && vk->vsync) ? 1u : 3u;
  uint32_t slot = vk ? (vk->frame_slot % max_in_flight) : 0u;
  if (!vk || !pixels || !vk->swapchain)
    return 0;
  if (!vk_ensure_staging(vk, (size_t)width * (size_t)height * 4u))
    return 0;
  if (width != vk->width || height != vk->height) {
    if (!vk_rebuild_swapchain(vk, width, height))
      return 0;
  }

  vk->wait_fences(vk->device, 1, &vk->fence[slot], VK_TRUE, ~0ULL);

  uint32_t img_idx = 0;
  VkResult r = vk->acquire_next(vk->device, vk->swapchain, ~0ULL, vk->sem_avail[slot],
                                VK_NULL_HANDLE, &img_idx);
  if (r == VK_ERROR_OUT_OF_DATE_KHR) {
    vk_rebuild_swapchain(vk, width, height);
    return 0;
  }
  if (r != VK_SUCCESS && r != VK_SUBOPTIMAL_KHR)
    return 0;
  vk->reset_fences(vk->device, 1, &vk->fence[slot]);

  /* Upload full frame on first pass or fallback, dirty subregion on SPIR-V pipeline. */
  int ux = 0, uy = 0, uw = vk->width, uh = vk->height;
  if (vk->has_pipeline && vk->canvas_initialized && dirty_w > 0 && dirty_h > 0) {
    ux = dirty_x < 0 ? 0 : dirty_x;
    uy = dirty_y < 0 ? 0 : dirty_y;
    uw = dirty_w;
    uh = dirty_h;
    if (ux + uw > vk->width)
      uw = vk->width - ux;
    if (uy + uh > vk->height)
      uh = vk->height - uy;
    if (uw <= 0 || uh <= 0) {
      ux = 0;
      uy = 0;
      uw = vk->width;
      uh = vk->height;
    }
  }

  /* Pack only the dirty subregion densely into the staging buffer. */
  uint32_t *dst = (uint32_t *)vk->staging_ptr[slot];
  if (ux == 0 && uw == vk->width && stride_px == vk->width) {
    memcpy(dst, pixels + (size_t)uy * (size_t)stride_px, (size_t)uw * (size_t)uh * 4u);
  } else {
    for (int row = 0; row < uh; row++) {
      memcpy(dst + (size_t)row * (size_t)uw,
             pixels + (size_t)(uy + row) * (size_t)stride_px + (size_t)ux, (size_t)uw * 4u);
    }
  }

  vk->reset_cmd_buf(vk->cmd_buf[slot], 0);
  VkCommandBufferBeginInfo bi = {VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO, NULL,
                                 VK_COMMAND_BUFFER_USAGE_ONE_TIME, NULL};
  vk->begin_cmd_buf(vk->cmd_buf[slot], &bi);

  if (vk->has_pipeline && vk->canvas_img && vk->framebuffers[img_idx]) {
    /* Transition canvas_img to TRANSFER_DST_OPTIMAL */
    VkImageMemoryBarrier b1;
    memset(&b1, 0, sizeof(b1));
    b1.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    b1.srcAccessMask = vk->canvas_initialized ? VK_ACCESS_SHADER_READ_BIT : 0;
    b1.dstAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    b1.oldLayout =
        vk->canvas_initialized ? VK_IMAGE_LAYOUT_SHADER_READ_OPT : VK_IMAGE_LAYOUT_UNDEFINED;
    b1.newLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPT;
    b1.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    b1.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    b1.image = vk->canvas_img;
    b1.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    b1.subresourceRange.levelCount = 1;
    b1.subresourceRange.layerCount = 1;
    vk->cmd_barrier(vk->cmd_buf[slot],
                    vk->canvas_initialized ? VK_PIPELINE_STAGE_FRAGMENT_SHADER
                                           : VK_PIPELINE_STAGE_TOP_OF_PIPE,
                    VK_PIPELINE_STAGE_TRANSFER, 0, 0, NULL, 0, NULL, 1, &b1);

    /* Copy dirty subregion into persistent GPU canvas_img */
    VkBufferImageCopy region;
    memset(&region, 0, sizeof(region));
    region.bufferRowLength = (uint32_t)uw;
    region.bufferImageHeight = (uint32_t)uh;
    region.imageSubresource.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    region.imageSubresource.layerCount = 1;
    region.imageOffset.x = ux;
    region.imageOffset.y = uy;
    region.imageExtent.width = (uint32_t)uw;
    region.imageExtent.height = (uint32_t)uh;
    region.imageExtent.depth = 1;
    vk->cmd_copy_buf_img(vk->cmd_buf[slot], vk->staging_buf[slot], vk->canvas_img,
                         VK_IMAGE_LAYOUT_TRANSFER_DST_OPT, 1, &region);

    /* Transition canvas_img to SHADER_READ_ONLY_OPTIMAL */
    VkImageMemoryBarrier b2 = b1;
    b2.srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    b2.dstAccessMask = VK_ACCESS_SHADER_READ_BIT;
    b2.oldLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPT;
    b2.newLayout = VK_IMAGE_LAYOUT_SHADER_READ_OPT;
    vk->cmd_barrier(vk->cmd_buf[slot], VK_PIPELINE_STAGE_TRANSFER,
                    VK_PIPELINE_STAGE_FRAGMENT_SHADER, 0, 0, NULL, 0, NULL, 1, &b2);
    vk->canvas_initialized = 1;

    /* Render fullscreen triangle via embedded SPIR-V 1.0 pipeline */
    float clear_col_xrgb[4] = {0.0f, 0.0f, 0.0f, 1.0f};
    VkRenderPassBeginInfo rpbi;
    memset(&rpbi, 0, sizeof(rpbi));
    rpbi.sType = VK_STRUCTURE_TYPE_RENDER_PASS_BEGIN_INFO;
    rpbi.renderPass = vk->render_pass;
    rpbi.framebuffer = vk->framebuffers[img_idx];
    rpbi.renderArea.extent.width = (uint32_t)vk->width;
    rpbi.renderArea.extent.height = (uint32_t)vk->height;
    rpbi.clearValueCount = 1;
    rpbi.pClearValues = clear_col_xrgb;
    vk->cmd_begin_rp(vk->cmd_buf[slot], &rpbi, VK_SUBPASS_CONTENTS_INLINE);
    vk->cmd_bind_pipe(vk->cmd_buf[slot], VK_PIPELINE_BIND_POINT_GRAPHICS, vk->pipeline);
    VkViewport vp = {0.0f, 0.0f, (float)vk->width, (float)vk->height, 0.0f, 1.0f};
    VkRect2D sc = {{0, 0}, {(uint32_t)vk->width, (uint32_t)vk->height}};
    vk->cmd_set_vp(vk->cmd_buf[slot], 0, 1, &vp);
    vk->cmd_set_scissor(vk->cmd_buf[slot], 0, 1, &sc);
    vk->cmd_bind_desc(vk->cmd_buf[slot], VK_PIPELINE_BIND_POINT_GRAPHICS, vk->pipe_layout, 0, 1,
                      &vk->desc_set, 0, NULL);
    vk->cmd_draw(vk->cmd_buf[slot], 3, 1, 0, 0);
    vk->cmd_end_rp(vk->cmd_buf[slot]);
  } else {
    /* Direct swapchain copy fallback */
    VkImage img = vk->images[img_idx];
    VkImageMemoryBarrier b1;
    memset(&b1, 0, sizeof(b1));
    b1.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    b1.dstAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    b1.oldLayout = VK_IMAGE_LAYOUT_UNDEFINED;
    b1.newLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPT;
    b1.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    b1.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    b1.image = img;
    b1.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    b1.subresourceRange.levelCount = 1;
    b1.subresourceRange.layerCount = 1;
    vk->cmd_barrier(vk->cmd_buf[slot], VK_PIPELINE_STAGE_TOP_OF_PIPE, VK_PIPELINE_STAGE_TRANSFER, 0,
                    0, NULL, 0, NULL, 1, &b1);

    VkBufferImageCopy region;
    memset(&region, 0, sizeof(region));
    region.bufferRowLength = (uint32_t)vk->width;
    region.bufferImageHeight = (uint32_t)vk->height;
    region.imageSubresource.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    region.imageSubresource.layerCount = 1;
    region.imageExtent.width = (uint32_t)vk->width;
    region.imageExtent.height = (uint32_t)vk->height;
    region.imageExtent.depth = 1;
    vk->cmd_copy_buf_img(vk->cmd_buf[slot], vk->staging_buf[slot], img,
                         VK_IMAGE_LAYOUT_TRANSFER_DST_OPT, 1, &region);

    VkImageMemoryBarrier b2 = b1;
    b2.srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    b2.dstAccessMask = 0;
    b2.oldLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPT;
    b2.newLayout = VK_IMAGE_LAYOUT_PRESENT_SRC_KHR;
    vk->cmd_barrier(vk->cmd_buf[slot], VK_PIPELINE_STAGE_TRANSFER, VK_PIPELINE_STAGE_BOTTOM_OF_PIPE,
                    0, 0, NULL, 0, NULL, 1, &b2);
  }

  vk->end_cmd_buf(vk->cmd_buf[slot]);

  VkFlags wait_stage =
      vk->has_pipeline ? VK_PIPELINE_STAGE_COLOR_ATTACH_OUT : VK_PIPELINE_STAGE_TRANSFER;
  VkSubmitInfo si;
  memset(&si, 0, sizeof(si));
  si.sType = VK_STRUCTURE_TYPE_SUBMIT_INFO;
  si.waitSemaphoreCount = 1;
  si.pWaitSemaphores = &vk->sem_avail[slot];
  si.pWaitDstStageMask = &wait_stage;
  si.commandBufferCount = 1;
  si.pCommandBuffers = &vk->cmd_buf[slot];
  uint32_t done_idx = img_idx < 8u ? img_idx : slot;
  si.signalSemaphoreCount = 1;
  si.pSignalSemaphores = &vk->sem_done[done_idx];
  vk->queue_submit(vk->queue, 1, &si, vk->fence[slot]);

  VkPresentInfoKHR pi;
  memset(&pi, 0, sizeof(pi));
  pi.sType = VK_STRUCTURE_TYPE_PRESENT_INFO_KHR;
  pi.waitSemaphoreCount = 1;
  pi.pWaitSemaphores = &vk->sem_done[done_idx];
  pi.swapchainCount = 1;
  pi.pSwapchains = &vk->swapchain;
  pi.pImageIndices = &img_idx;
  VkResult pr = vk->queue_present(vk->queue, &pi);
  if (pr == VK_ERROR_OUT_OF_DATE_KHR || pr == VK_SUBOPTIMAL_KHR) {
    vk_rebuild_swapchain(vk, width, height);
  }
  vk->frame_slot++;
  return 1;
}

static void vk_emit_sdf_range(VkWaylandCtx *vk, uint32_t slot, int start, int end,
                              const VkImgSpan *img_spans, int img_span_count,
                              const int *tid_to_slot) {
  if (end <= start)
    return;
  VkDescriptorSet cur_ds = vk->sdf_desc_set[slot];
  int span_i = 0;
  for (; span_i < img_span_count && img_spans[span_i].inst_idx < start; span_i++) {
    uint32_t tid = img_spans[span_i].tid;
    int k = (tid < UI_MAX_TEXTURES) ? tid_to_slot[tid] : -1;
    cur_ds = (k >= 0 && vk->tex_cache[k].desc_set[slot]) ? vk->tex_cache[k].desc_set[slot]
                                                         : vk->sdf_desc_set[slot];
  }
  vk->cmd_bind_desc(vk->cmd_buf[slot], VK_PIPELINE_BIND_POINT_GRAPHICS, vk->sdf_pipe_layout, 0, 1,
                    &cur_ds, 0, NULL);

  int batch_start = start;
  for (; span_i < img_span_count && img_spans[span_i].inst_idx < end; span_i++) {
    int sidx = img_spans[span_i].inst_idx;
    if (sidx > batch_start) {
      vk->cmd_draw(vk->cmd_buf[slot], 6, (uint32_t)(sidx - batch_start), 0, (uint32_t)batch_start);
    }
    uint32_t tid = img_spans[span_i].tid;
    int k = (tid < UI_MAX_TEXTURES) ? tid_to_slot[tid] : -1;
    VkDescriptorSet next_ds = (k >= 0 && vk->tex_cache[k].desc_set[slot])
                                  ? vk->tex_cache[k].desc_set[slot]
                                  : vk->sdf_desc_set[slot];
    if (next_ds != cur_ds) {
      vk->cmd_bind_desc(vk->cmd_buf[slot], VK_PIPELINE_BIND_POINT_GRAPHICS, vk->sdf_pipe_layout, 0,
                        1, &next_ds, 0, NULL);
      cur_ds = next_ds;
    }
    batch_start = sidx;
  }
  if (end > batch_start) {
    vk->cmd_draw(vk->cmd_buf[slot], 6, (uint32_t)(end - batch_start), 0, (uint32_t)batch_start);
  }
}

VkGpuInstance *vk_wl_begin_sdf_frame(VkWaylandCtx *vk, int max_inst, int width, int height,
                                     uint32_t *out_slot, uint32_t *out_img_idx) {
  if (!vk || !vk->has_sdf_pipeline || !vk->swapchain)
    return NULL;
  if (width != vk->width || height != vk->height) {
    if (!vk_rebuild_swapchain(vk, width, height))
      return NULL;
  }
  if (!vk->framebuffers[0])
    return NULL;

  size_t inst_bytes = (size_t)(max_inst > 0 ? max_inst : 1) * sizeof(VkGpuInstance);
  if (!vk_ensure_sdf_buffers(vk, inst_bytes))
    return NULL;

  uint32_t max_in_flight = vk->vsync ? 1u : 3u;
  uint32_t slot = vk->frame_slot % max_in_flight;
  vk->wait_fences(vk->device, 1, &vk->fence[slot], VK_TRUE, ~0ULL);

  uint32_t img_idx = 0;
  VkResult r = vk->acquire_next(vk->device, vk->swapchain, ~0ULL, vk->sem_avail[slot],
                                VK_NULL_HANDLE, &img_idx);
  if (r == VK_ERROR_OUT_OF_DATE_KHR) {
    vk_rebuild_swapchain(vk, width, height);
    return NULL;
  }
  if (r != VK_SUCCESS && r != VK_SUBOPTIMAL_KHR)
    return NULL;
  vk->reset_fences(vk->device, 1, &vk->fence[slot]);

  if (out_slot)
    *out_slot = slot;
  if (out_img_idx)
    *out_img_idx = img_idx;

  if (vk->sdf_is_device_local && !vk->sdf_is_rebar && vk->sdf_stage_ptr[slot]) {
    return (VkGpuInstance *)vk->sdf_stage_ptr[slot];
  }
  return (VkGpuInstance *)vk->sdf_ptr[slot];
}

int vk_wl_submit_sdf_frame(VkWaylandCtx *vk, uint32_t slot, uint32_t img_idx, int draw_count,
                           int first_glass, const VkImgSpan *img_spans, int img_span_count,
                           const uint32_t *used_tids, int used_tid_count, const uint8_t *font_atlas,
                           int atlas_w, int atlas_h, int atlas_dy0, int atlas_dy1,
                           uint64_t atlas_ver, int *out_drawn) {
  if (!vk || !vk->has_sdf_pipeline || !vk->swapchain)
    return 0;

  int need_font_upload = 0;
  int fu_y0 = 0, fu_h = 0;
  size_t font_bytes = 0;
  if (font_atlas && atlas_w > 0 && atlas_h > 0) {
    if (vk->font_w != atlas_w || vk->font_h != atlas_h || !vk->font_img) {
      if (!vk_ensure_font_image(vk, atlas_w, atlas_h))
        return 0;
    }
    if (!vk->font_initialized) {
      fu_y0 = 0;
      fu_h = atlas_h;
      font_bytes = (size_t)atlas_w * (size_t)fu_h;
      need_font_upload = 1;
    } else if (vk->font_ver != atlas_ver) {
      if (atlas_dy1 > atlas_dy0 && atlas_dy0 >= 0 && atlas_dy1 <= atlas_h) {
        fu_y0 = atlas_dy0;
        fu_h = atlas_dy1 - atlas_dy0;
      } else {
        fu_y0 = 0;
        fu_h = atlas_h;
      }
      font_bytes = (size_t)atlas_w * (size_t)fu_h;
      need_font_upload = 1;
    }
  }

  int tid_to_slot[UI_MAX_TEXTURES];
  for (int i = 0; i < UI_MAX_TEXTURES; i++)
    tid_to_slot[i] = -1;

  struct {
    int slot_idx;
    size_t off;
    size_t bytes;
    const UITexture *tex;
  } up_list[VK_MAX_IMG_SLOTS];
  int up_count = 0;
  size_t stage_off = (font_bytes + 255u) & ~255u;

  for (int i = 0; i < used_tid_count && up_count < VK_MAX_IMG_SLOTS; i++) {
    uint32_t tid = used_tids[i];
    if (tid == 0 || tid >= UI_MAX_TEXTURES)
      continue;
    const UITexture *tex = ui_texture_get(tid);
    if (!tex || !tex->rgba)
      continue;
    int need_up = 0;
    int k = vk_find_or_alloc_tex_slot(vk, tid, tex->w, tex->h, tex->version, &need_up);
    if (k < 0)
      continue;
    tid_to_slot[tid] = k;
    if (need_up) {
      size_t bytes = (size_t)tex->w * (size_t)tex->h * 4u;
      up_list[up_count].slot_idx = k;
      up_list[up_count].off = stage_off;
      up_list[up_count].bytes = bytes;
      up_list[up_count].tex = tex;
      up_count++;
      stage_off = (stage_off + bytes + 255u) & ~255u;
    }
  }

  if (need_font_upload || up_count > 0) {
    if (!vk_ensure_staging(vk, stage_off))
      return 0;
  }

  if (need_font_upload) {
    memcpy(vk->staging_ptr[slot], font_atlas + (size_t)fu_y0 * (size_t)atlas_w, font_bytes);
  }
  for (int i = 0; i < up_count; i++) {
    memcpy((uint8_t *)vk->staging_ptr[slot] + up_list[i].off, up_list[i].tex->rgba,
           up_list[i].bytes);
  }

  size_t draw_bytes = (size_t)(draw_count > 0 ? draw_count : 0) * sizeof(VkGpuInstance);
  int need_ssbo_copy = (vk->sdf_is_device_local && !vk->sdf_is_rebar && draw_count > 0 &&
                        vk->sdf_stage_buf[slot] && vk->cmd_copy_buf);

  vk->reset_cmd_buf(vk->cmd_buf[slot], 0);
  VkCommandBufferBeginInfo bi = {VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO, NULL,
                                 VK_COMMAND_BUFFER_USAGE_ONE_TIME, NULL};
  vk->begin_cmd_buf(vk->cmd_buf[slot], &bi);

  if (need_ssbo_copy) {
    VkBufferCopy bc = {0, 0, (VkDeviceSize)draw_bytes};
    vk->cmd_copy_buf(vk->cmd_buf[slot], vk->sdf_stage_buf[slot], vk->sdf_buf[slot], 1, &bc);
    VkBufferMemoryBarrier bb;
    memset(&bb, 0, sizeof(bb));
    bb.sType = VK_STRUCTURE_TYPE_BUFFER_MEMORY_BARRIER;
    bb.srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    bb.dstAccessMask = VK_ACCESS_SHADER_READ_BIT;
    bb.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    bb.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    bb.buffer = vk->sdf_buf[slot];
    bb.offset = 0;
    bb.size = (VkDeviceSize)draw_bytes;
    vk->cmd_barrier(vk->cmd_buf[slot], VK_PIPELINE_STAGE_TRANSFER, VK_PIPELINE_STAGE_VERTEX_SHADER,
                    0, 0, NULL, 1, &bb, 0, NULL);
  }

  if (need_font_upload) {
    VkImageMemoryBarrier b1;
    memset(&b1, 0, sizeof(b1));
    b1.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    b1.srcAccessMask = vk->font_initialized ? VK_ACCESS_SHADER_READ_BIT : 0;
    b1.dstAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    b1.oldLayout =
        vk->font_initialized ? VK_IMAGE_LAYOUT_SHADER_READ_OPT : VK_IMAGE_LAYOUT_UNDEFINED;
    b1.newLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPT;
    b1.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    b1.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    b1.image = vk->font_img;
    b1.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    b1.subresourceRange.levelCount = 1;
    b1.subresourceRange.layerCount = 1;
    vk->cmd_barrier(vk->cmd_buf[slot],
                    vk->font_initialized ? VK_PIPELINE_STAGE_FRAGMENT_SHADER
                                         : VK_PIPELINE_STAGE_TOP_OF_PIPE,
                    VK_PIPELINE_STAGE_TRANSFER, 0, 0, NULL, 0, NULL, 1, &b1);

    VkBufferImageCopy reg;
    memset(&reg, 0, sizeof(reg));
    reg.bufferRowLength = (uint32_t)atlas_w;
    reg.bufferImageHeight = (uint32_t)fu_h;
    reg.imageSubresource.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    reg.imageSubresource.layerCount = 1;
    reg.imageOffset.y = fu_y0;
    reg.imageExtent.width = (uint32_t)atlas_w;
    reg.imageExtent.height = (uint32_t)fu_h;
    reg.imageExtent.depth = 1;
    vk->cmd_copy_buf_img(vk->cmd_buf[slot], vk->staging_buf[slot], vk->font_img,
                         VK_IMAGE_LAYOUT_TRANSFER_DST_OPT, 1, &reg);

    VkImageMemoryBarrier b2 = b1;
    b2.srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    b2.dstAccessMask = VK_ACCESS_SHADER_READ_BIT;
    b2.oldLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPT;
    b2.newLayout = VK_IMAGE_LAYOUT_SHADER_READ_OPT;
    vk->cmd_barrier(vk->cmd_buf[slot], VK_PIPELINE_STAGE_TRANSFER,
                    VK_PIPELINE_STAGE_FRAGMENT_SHADER, 0, 0, NULL, 0, NULL, 1, &b2);
    vk->font_initialized = 1;
    vk->font_ver = atlas_ver;
  } else if (!vk->font_initialized && vk->font_img) {
    VkImageMemoryBarrier b1;
    memset(&b1, 0, sizeof(b1));
    b1.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    b1.dstAccessMask = VK_ACCESS_SHADER_READ_BIT;
    b1.oldLayout = VK_IMAGE_LAYOUT_UNDEFINED;
    b1.newLayout = VK_IMAGE_LAYOUT_SHADER_READ_OPT;
    b1.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    b1.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    b1.image = vk->font_img;
    b1.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    b1.subresourceRange.levelCount = 1;
    b1.subresourceRange.layerCount = 1;
    vk->cmd_barrier(vk->cmd_buf[slot], VK_PIPELINE_STAGE_TOP_OF_PIPE,
                    VK_PIPELINE_STAGE_FRAGMENT_SHADER, 0, 0, NULL, 0, NULL, 1, &b1);
    vk->font_initialized = 1;
  }

  if (!vk->img_initialized && vk->img_tex) {
    VkImageMemoryBarrier ib1;
    memset(&ib1, 0, sizeof(ib1));
    ib1.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    ib1.dstAccessMask = VK_ACCESS_SHADER_READ_BIT;
    ib1.oldLayout = VK_IMAGE_LAYOUT_UNDEFINED;
    ib1.newLayout = VK_IMAGE_LAYOUT_SHADER_READ_OPT;
    ib1.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    ib1.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    ib1.image = vk->img_tex;
    ib1.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    ib1.subresourceRange.levelCount = 1;
    ib1.subresourceRange.layerCount = 1;
    vk->cmd_barrier(vk->cmd_buf[slot], VK_PIPELINE_STAGE_TOP_OF_PIPE,
                    VK_PIPELINE_STAGE_FRAGMENT_SHADER, 0, 0, NULL, 0, NULL, 1, &ib1);
    vk->img_initialized = 1;
  }

  for (int i = 0; i < up_count; i++) {
    VkTexSlot *ts = &vk->tex_cache[up_list[i].slot_idx];
    const UITexture *tex = up_list[i].tex;
    VkImageMemoryBarrier ib1;
    memset(&ib1, 0, sizeof(ib1));
    ib1.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    ib1.srcAccessMask = ts->initialized ? VK_ACCESS_SHADER_READ_BIT : 0;
    ib1.dstAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    ib1.oldLayout = ts->initialized ? VK_IMAGE_LAYOUT_SHADER_READ_OPT : VK_IMAGE_LAYOUT_UNDEFINED;
    ib1.newLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPT;
    ib1.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    ib1.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    ib1.image = ts->img;
    ib1.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    ib1.subresourceRange.levelCount = 1;
    ib1.subresourceRange.layerCount = 1;
    vk->cmd_barrier(vk->cmd_buf[slot],
                    ts->initialized ? VK_PIPELINE_STAGE_FRAGMENT_SHADER
                                    : VK_PIPELINE_STAGE_TOP_OF_PIPE,
                    VK_PIPELINE_STAGE_TRANSFER, 0, 0, NULL, 0, NULL, 1, &ib1);

    VkBufferImageCopy ireg;
    memset(&ireg, 0, sizeof(ireg));
    ireg.bufferOffset = (VkDeviceSize)up_list[i].off;
    ireg.bufferRowLength = (uint32_t)tex->w;
    ireg.bufferImageHeight = (uint32_t)tex->h;
    ireg.imageSubresource.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    ireg.imageSubresource.layerCount = 1;
    ireg.imageExtent.width = (uint32_t)tex->w;
    ireg.imageExtent.height = (uint32_t)tex->h;
    ireg.imageExtent.depth = 1;
    vk->cmd_copy_buf_img(vk->cmd_buf[slot], vk->staging_buf[slot], ts->img,
                         VK_IMAGE_LAYOUT_TRANSFER_DST_OPT, 1, &ireg);

    VkImageMemoryBarrier ib2 = ib1;
    ib2.srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    ib2.dstAccessMask = VK_ACCESS_SHADER_READ_BIT;
    ib2.oldLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPT;
    ib2.newLayout = VK_IMAGE_LAYOUT_SHADER_READ_OPT;
    vk->cmd_barrier(vk->cmd_buf[slot], VK_PIPELINE_STAGE_TRANSFER,
                    VK_PIPELINE_STAGE_FRAGMENT_SHADER, 0, 0, NULL, 0, NULL, 1, &ib2);
    ts->initialized = 1;
    ts->ver = tex->version;
  }

  int use_kawase = (first_glass >= 0 && vk->has_kawase && vk->swapchain_can_copy &&
                    vk->cmd_blit_img && vk->render_pass_load);
  vk->frame_gen++;

  if (use_kawase && vk_ensure_blur_targets(vk, (vk->width + 1) / 2, (vk->height + 1) / 2)) {
    /* Dual-Pass Hardware Kawase Backdrop Blur for UI_CMD_GLASS */
    VkViewport vp = {0.0f, 0.0f, (float)vk->width, (float)vk->height, 0.0f, 1.0f};
    VkRect2D sc = {{0, 0}, {(uint32_t)vk->width, (uint32_t)vk->height}};
    float pc_res[2] = {(float)vk->width, (float)vk->height};

    /* Background UI and canvas before the first glass panel */
    float clear_col[4] = {0.0f, 0.0f, 0.0f, 1.0f};
    VkRenderPassBeginInfo rpbi;
    memset(&rpbi, 0, sizeof(rpbi));
    rpbi.sType = VK_STRUCTURE_TYPE_RENDER_PASS_BEGIN_INFO;
    rpbi.renderPass = vk->render_pass;
    rpbi.framebuffer = vk->framebuffers[img_idx];
    rpbi.renderArea = sc;
    rpbi.clearValueCount = 1;
    rpbi.pClearValues = clear_col;
    vk->cmd_begin_rp(vk->cmd_buf[slot], &rpbi, VK_SUBPASS_CONTENTS_INLINE);
    vk->cmd_bind_pipe(vk->cmd_buf[slot], VK_PIPELINE_BIND_POINT_GRAPHICS, vk->sdf_pipeline);
    vk->cmd_set_vp(vk->cmd_buf[slot], 0, 1, &vp);
    vk->cmd_set_scissor(vk->cmd_buf[slot], 0, 1, &sc);
    vk->cmd_push_const(vk->cmd_buf[slot], vk->sdf_pipe_layout, VK_SHADER_STAGE_VERTEX_BIT, 0, 8,
                       pc_res);
    if (first_glass > 0) {
      vk_emit_sdf_range(vk, slot, 0, first_glass, img_spans, img_span_count, tid_to_slot);
    }
    vk->cmd_end_rp(vk->cmd_buf[slot]);

    /* Blit swapchain -> half-res blur_img[0] (linear 2x2 downsample) */
    VkImageMemoryBarrier pre[2];
    memset(pre, 0, sizeof(pre));
    pre[0].sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    pre[0].srcAccessMask = VK_ACCESS_COLOR_ATTACH_WRITE_BIT;
    pre[0].dstAccessMask = VK_ACCESS_TRANSFER_READ_BIT;
    pre[0].oldLayout = VK_IMAGE_LAYOUT_PRESENT_SRC_KHR;
    pre[0].newLayout = VK_IMAGE_LAYOUT_TRANSFER_SRC_OPT;
    pre[0].srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    pre[0].dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    pre[0].image = vk->images[img_idx];
    pre[0].subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    pre[0].subresourceRange.levelCount = 1;
    pre[0].subresourceRange.layerCount = 1;

    pre[1].sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    pre[1].srcAccessMask = 0;
    pre[1].dstAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    pre[1].oldLayout = VK_IMAGE_LAYOUT_UNDEFINED;
    pre[1].newLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPT;
    pre[1].srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    pre[1].dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    pre[1].image = vk->blur_img[0];
    pre[1].subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    pre[1].subresourceRange.levelCount = 1;
    pre[1].subresourceRange.layerCount = 1;
    vk->cmd_barrier(vk->cmd_buf[slot], VK_PIPELINE_STAGE_COLOR_ATTACH_OUT,
                    VK_PIPELINE_STAGE_TRANSFER, 0, 0, NULL, 0, NULL, 2, pre);

    VkImageBlit blit;
    memset(&blit, 0, sizeof(blit));
    blit.srcSubresource.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    blit.srcSubresource.layerCount = 1;
    blit.srcOffsets[1].x = vk->width;
    blit.srcOffsets[1].y = vk->height;
    blit.srcOffsets[1].z = 1;
    blit.dstSubresource.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    blit.dstSubresource.layerCount = 1;
    blit.dstOffsets[1].x = vk->blur_w;
    blit.dstOffsets[1].y = vk->blur_h;
    blit.dstOffsets[1].z = 1;
    vk->cmd_blit_img(vk->cmd_buf[slot], vk->images[img_idx], VK_IMAGE_LAYOUT_TRANSFER_SRC_OPT,
                     vk->blur_img[0], VK_IMAGE_LAYOUT_TRANSFER_DST_OPT, 1, &blit, VK_FILTER_LINEAR);

    VkImageMemoryBarrier post[2];
    memset(post, 0, sizeof(post));
    post[0].sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    post[0].srcAccessMask = VK_ACCESS_TRANSFER_READ_BIT;
    post[0].dstAccessMask = VK_ACCESS_COLOR_ATTACH_WRITE_BIT;
    post[0].oldLayout = VK_IMAGE_LAYOUT_TRANSFER_SRC_OPT;
    post[0].newLayout = VK_IMAGE_LAYOUT_PRESENT_SRC_KHR;
    post[0].srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    post[0].dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    post[0].image = vk->images[img_idx];
    post[0].subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    post[0].subresourceRange.levelCount = 1;
    post[0].subresourceRange.layerCount = 1;

    post[1].sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
    post[1].srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    post[1].dstAccessMask = VK_ACCESS_SHADER_READ_BIT;
    post[1].oldLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPT;
    post[1].newLayout = VK_IMAGE_LAYOUT_SHADER_READ_OPT;
    post[1].srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    post[1].dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
    post[1].image = vk->blur_img[0];
    post[1].subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    post[1].subresourceRange.levelCount = 1;
    post[1].subresourceRange.layerCount = 1;
    vk->cmd_barrier(vk->cmd_buf[slot], VK_PIPELINE_STAGE_TRANSFER,
                    VK_PIPELINE_STAGE_COLOR_ATTACH_OUT | VK_PIPELINE_STAGE_FRAGMENT_SHADER, 0, 0,
                    NULL, 0, NULL, 2, post);

    /* Kawase Pass 1: blur_img[0] -> blur_img[1] (offset 1.5) */
    VkViewport bvp = {0.0f, 0.0f, (float)vk->blur_w, (float)vk->blur_h, 0.0f, 1.0f};
    VkRect2D bsc = {{0, 0}, {(uint32_t)vk->blur_w, (uint32_t)vk->blur_h}};
    float kpc1[4] = {1.0f / (float)vk->blur_w, 1.0f / (float)vk->blur_h, 1.5f, 0.0f};
    VkRenderPassBeginInfo krp;
    memset(&krp, 0, sizeof(krp));
    krp.sType = VK_STRUCTURE_TYPE_RENDER_PASS_BEGIN_INFO;
    krp.renderPass = vk->kawase_rp;
    krp.framebuffer = vk->blur_fb[1];
    krp.renderArea = bsc;
    vk->cmd_begin_rp(vk->cmd_buf[slot], &krp, VK_SUBPASS_CONTENTS_INLINE);
    vk->cmd_bind_pipe(vk->cmd_buf[slot], VK_PIPELINE_BIND_POINT_GRAPHICS, vk->kawase_pipeline);
    vk->cmd_set_vp(vk->cmd_buf[slot], 0, 1, &bvp);
    vk->cmd_set_scissor(vk->cmd_buf[slot], 0, 1, &bsc);
    vk->cmd_bind_desc(vk->cmd_buf[slot], VK_PIPELINE_BIND_POINT_GRAPHICS, vk->kawase_pipe_layout, 0,
                      1, &vk->kawase_desc_set[0], 0, NULL);
    vk->cmd_push_const(vk->cmd_buf[slot], vk->kawase_pipe_layout, VK_SHADER_STAGE_FRAGMENT_BIT, 0,
                       16, kpc1);
    vk->cmd_draw(vk->cmd_buf[slot], 3, 1, 0, 0);
    vk->cmd_end_rp(vk->cmd_buf[slot]);

    /* Kawase Pass 2: blur_img[1] -> blur_img[0] (offset 2.5) */
    float kpc2[4] = {1.0f / (float)vk->blur_w, 1.0f / (float)vk->blur_h, 2.5f, 0.0f};
    krp.framebuffer = vk->blur_fb[0];
    vk->cmd_begin_rp(vk->cmd_buf[slot], &krp, VK_SUBPASS_CONTENTS_INLINE);
    vk->cmd_bind_pipe(vk->cmd_buf[slot], VK_PIPELINE_BIND_POINT_GRAPHICS, vk->kawase_pipeline);
    vk->cmd_set_vp(vk->cmd_buf[slot], 0, 1, &bvp);
    vk->cmd_set_scissor(vk->cmd_buf[slot], 0, 1, &bsc);
    vk->cmd_bind_desc(vk->cmd_buf[slot], VK_PIPELINE_BIND_POINT_GRAPHICS, vk->kawase_pipe_layout, 0,
                      1, &vk->kawase_desc_set[1], 0, NULL);
    vk->cmd_push_const(vk->cmd_buf[slot], vk->kawase_pipe_layout, VK_SHADER_STAGE_FRAGMENT_BIT, 0,
                       16, kpc2);
    vk->cmd_draw(vk->cmd_buf[slot], 3, 1, 0, 0);
    vk->cmd_end_rp(vk->cmd_buf[slot]);
    vk->blur_initialized = 1;

    /* Glass panels and foreground widgets over blurred backdrop */
    rpbi.renderPass = vk->render_pass_load;
    rpbi.clearValueCount = 0;
    rpbi.pClearValues = NULL;
    vk->cmd_begin_rp(vk->cmd_buf[slot], &rpbi, VK_SUBPASS_CONTENTS_INLINE);
    vk->cmd_bind_pipe(vk->cmd_buf[slot], VK_PIPELINE_BIND_POINT_GRAPHICS, vk->sdf_pipeline);
    vk->cmd_set_vp(vk->cmd_buf[slot], 0, 1, &vp);
    vk->cmd_set_scissor(vk->cmd_buf[slot], 0, 1, &sc);
    vk->cmd_push_const(vk->cmd_buf[slot], vk->sdf_pipe_layout, VK_SHADER_STAGE_VERTEX_BIT, 0, 8,
                       pc_res);
    vk_emit_sdf_range(vk, slot, first_glass, draw_count, img_spans, img_span_count, tid_to_slot);
    vk->cmd_end_rp(vk->cmd_buf[slot]);
  } else {
    if (vk->blur_img[0] && !vk->blur_initialized) {
      VkImageMemoryBarrier bb;
      memset(&bb, 0, sizeof(bb));
      bb.sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER;
      bb.dstAccessMask = VK_ACCESS_SHADER_READ_BIT;
      bb.oldLayout = VK_IMAGE_LAYOUT_UNDEFINED;
      bb.newLayout = VK_IMAGE_LAYOUT_SHADER_READ_OPT;
      bb.srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
      bb.dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED;
      bb.image = vk->blur_img[0];
      bb.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
      bb.subresourceRange.levelCount = 1;
      bb.subresourceRange.layerCount = 1;
      vk->cmd_barrier(vk->cmd_buf[slot], VK_PIPELINE_STAGE_TOP_OF_PIPE,
                      VK_PIPELINE_STAGE_FRAGMENT_SHADER, 0, 0, NULL, 0, NULL, 1, &bb);
      vk->blur_initialized = 1;
    }
    float clear_col[4] = {0.0f, 0.0f, 0.0f, 1.0f};
    VkRenderPassBeginInfo rpbi;
    memset(&rpbi, 0, sizeof(rpbi));
    rpbi.sType = VK_STRUCTURE_TYPE_RENDER_PASS_BEGIN_INFO;
    rpbi.renderPass = vk->render_pass;
    rpbi.framebuffer = vk->framebuffers[img_idx];
    rpbi.renderArea.offset.x = 0;
    rpbi.renderArea.offset.y = 0;
    rpbi.renderArea.extent.width = (uint32_t)vk->width;
    rpbi.renderArea.extent.height = (uint32_t)vk->height;
    rpbi.clearValueCount = 1;
    rpbi.pClearValues = clear_col;
    vk->cmd_begin_rp(vk->cmd_buf[slot], &rpbi, VK_SUBPASS_CONTENTS_INLINE);

    vk->cmd_bind_pipe(vk->cmd_buf[slot], VK_PIPELINE_BIND_POINT_GRAPHICS, vk->sdf_pipeline);
    VkViewport vp = {0.0f, 0.0f, (float)vk->width, (float)vk->height, 0.0f, 1.0f};
    VkRect2D sc = {{0, 0}, {(uint32_t)vk->width, (uint32_t)vk->height}};
    vk->cmd_set_vp(vk->cmd_buf[slot], 0, 1, &vp);
    vk->cmd_set_scissor(vk->cmd_buf[slot], 0, 1, &sc);
    float pc_res[2] = {(float)vk->width, (float)vk->height};
    vk->cmd_push_const(vk->cmd_buf[slot], vk->sdf_pipe_layout, VK_SHADER_STAGE_VERTEX_BIT, 0, 8,
                       pc_res);
    if (draw_count > 0) {
      vk_emit_sdf_range(vk, slot, 0, draw_count, img_spans, img_span_count, tid_to_slot);
    }
    vk->cmd_end_rp(vk->cmd_buf[slot]);
  }
  vk->end_cmd_buf(vk->cmd_buf[slot]);

  VkFlags wait_stage = VK_PIPELINE_STAGE_COLOR_ATTACH_OUT;
  VkSubmitInfo si;
  memset(&si, 0, sizeof(si));
  si.sType = VK_STRUCTURE_TYPE_SUBMIT_INFO;
  si.waitSemaphoreCount = 1;
  si.pWaitSemaphores = &vk->sem_avail[slot];
  si.pWaitDstStageMask = &wait_stage;
  si.commandBufferCount = 1;
  si.pCommandBuffers = &vk->cmd_buf[slot];
  uint32_t done_idx = img_idx < 8u ? img_idx : slot;
  si.signalSemaphoreCount = 1;
  si.pSignalSemaphores = &vk->sem_done[done_idx];
  vk->queue_submit(vk->queue, 1, &si, vk->fence[slot]);

  VkPresentInfoKHR pi;
  memset(&pi, 0, sizeof(pi));
  pi.sType = VK_STRUCTURE_TYPE_PRESENT_INFO_KHR;
  pi.waitSemaphoreCount = 1;
  pi.pWaitSemaphores = &vk->sem_done[done_idx];
  pi.swapchainCount = 1;
  pi.pSwapchains = &vk->swapchain;
  pi.pImageIndices = &img_idx;
  VkResult pr = vk->queue_present(vk->queue, &pi);
  if (pr == VK_ERROR_OUT_OF_DATE_KHR || pr == VK_SUBOPTIMAL_KHR) {
    vk_rebuild_swapchain(vk, vk->width, vk->height);
  } else if (img_idx < 8u) {
    vk->swap_img_gen[img_idx] = vk->frame_gen;
  }
  vk->frame_slot++;
  if (out_drawn)
    *out_drawn = draw_count;
  return 1;
}
