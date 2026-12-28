/* Vulkan 1.0 instance/device creation, teardown, VSync, resize, and status queries. */
VkWaylandCtx *vk_wl_create(void *wl_display, void *wl_surface, int width, int height, int vsync,
                           char *err_buf, int err_len) {
  void *lib = dlopen("libvulkan.so.1", RTLD_LAZY | RTLD_LOCAL);
  if (!lib) {
    snprintf(err_buf, (size_t)err_len, "libvulkan.so.1 not found");
    return NULL;
  }

  PFN_vkGetInstanceProcAddr get_iproc =
      (PFN_vkGetInstanceProcAddr)dlsym(lib, "vkGetInstanceProcAddr");
  if (!get_iproc) {
    snprintf(err_buf, (size_t)err_len, "vkGetInstanceProcAddr missing in libvulkan.so.1");
    dlclose(lib);
    return NULL;
  }
  PFN_vkCreateInstance create_inst = (PFN_vkCreateInstance)get_iproc(NULL, "vkCreateInstance");
  if (!create_inst) {
    snprintf(err_buf, (size_t)err_len, "vkCreateInstance unavailable");
    dlclose(lib);
    return NULL;
  }

  VkWaylandCtx *vk = (VkWaylandCtx *)calloc(1, sizeof(VkWaylandCtx));
  if (!vk) {
    dlclose(lib);
    return NULL;
  }
  vk->lib = lib;
  vk->vsync = vsync;
  vk->fmt = VK_FORMAT_B8G8R8A8_UNORM;
  vk->get_inst_proc = get_iproc;

  VkApplicationInfo app;
  memset(&app, 0, sizeof(app));
  app.sType = VK_STRUCTURE_TYPE_APPLICATION_INFO;
  app.pApplicationName = "UI Engine v21";
  app.pEngineName = "UI Engine";
  app.apiVersion = (1u << 22);

  const char *inst_exts[] = {"VK_KHR_surface", "VK_KHR_wayland_surface"};
  VkInstanceCreateInfo ici;
  memset(&ici, 0, sizeof(ici));
  ici.sType = VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO;
  ici.pApplicationInfo = &app;
  ici.enabledExtensionCount = 2;
  ici.ppEnabledExtensionNames = inst_exts;

  if (create_inst(&ici, NULL, &vk->instance) != VK_SUCCESS) {
    snprintf(err_buf, (size_t)err_len, "vkCreateInstance failed (VK_KHR_wayland_surface missing?)");
    dlclose(lib);
    free(vk);
    return NULL;
  }

  vk->destroy_instance = (PFN_vkDestroyInstance)get_iproc(vk->instance, "vkDestroyInstance");
  vk->get_dev_proc = (PFN_vkGetDeviceProcAddr)get_iproc(vk->instance, "vkGetDeviceProcAddr");
  vk->destroy_surface = (PFN_vkDestroySurfaceKHR)get_iproc(vk->instance, "vkDestroySurfaceKHR");
  vk->get_surf_caps = (PFN_vkGetPhysicalDeviceSurfaceCapabilitiesKHR)get_iproc(
      vk->instance, "vkGetPhysicalDeviceSurfaceCapabilitiesKHR");
  vk->get_surf_modes = (PFN_vkGetPhysicalDeviceSurfacePresentModesKHR)get_iproc(
      vk->instance, "vkGetPhysicalDeviceSurfacePresentModesKHR");
  vk->get_mem_props = (PFN_vkGetPhysicalDeviceMemoryProperties)get_iproc(
      vk->instance, "vkGetPhysicalDeviceMemoryProperties");

  PFN_vkCreateWaylandSurfaceKHR create_wl_surf =
      (PFN_vkCreateWaylandSurfaceKHR)get_iproc(vk->instance, "vkCreateWaylandSurfaceKHR");
  PFN_vkEnumeratePhysicalDevices enum_phys =
      (PFN_vkEnumeratePhysicalDevices)get_iproc(vk->instance, "vkEnumeratePhysicalDevices");
  PFN_vkGetPhysicalDeviceProperties get_props =
      (PFN_vkGetPhysicalDeviceProperties)get_iproc(vk->instance, "vkGetPhysicalDeviceProperties");
  PFN_vkGetPhysicalDeviceQueueFamilyProperties get_qprops =
      (PFN_vkGetPhysicalDeviceQueueFamilyProperties)get_iproc(
          vk->instance, "vkGetPhysicalDeviceQueueFamilyProperties");
  PFN_vkGetPhysicalDeviceSurfaceSupportKHR get_surf_sup =
      (PFN_vkGetPhysicalDeviceSurfaceSupportKHR)get_iproc(vk->instance,
                                                          "vkGetPhysicalDeviceSurfaceSupportKHR");
  PFN_vkCreateDevice create_dev = (PFN_vkCreateDevice)get_iproc(vk->instance, "vkCreateDevice");

  if (!create_wl_surf || !enum_phys || !create_dev || !vk->get_dev_proc) {
    snprintf(err_buf, (size_t)err_len, "Vulkan instance functions missing");
    vk_wl_destroy(vk);
    return NULL;
  }

  VkWaylandSurfaceCreateInfoKHR wsci = {VK_STRUCTURE_TYPE_WAYLAND_SURFACE_CREATE_INFO_KHR, NULL, 0,
                                        wl_display, wl_surface};
  if (create_wl_surf(vk->instance, &wsci, NULL, &vk->surface) != VK_SUCCESS) {
    snprintf(err_buf, (size_t)err_len, "vkCreateWaylandSurfaceKHR failed");
    vk_wl_destroy(vk);
    return NULL;
  }

  uint32_t dcnt = 0;
  enum_phys(vk->instance, &dcnt, NULL);
  if (dcnt == 0) {
    snprintf(err_buf, (size_t)err_len, "no Vulkan physical devices found");
    vk_wl_destroy(vk);
    return NULL;
  }
  if (dcnt > 8)
    dcnt = 8;
  VkPhysicalDevice devs[8];
  enum_phys(vk->instance, &dcnt, devs);

  vk->qfamily = ~0U;
  for (uint32_t i = 0; i < dcnt; i++) {
    uint32_t qcnt = 0;
    get_qprops(devs[i], &qcnt, NULL);
    if (qcnt > 16)
      qcnt = 16;
    VkQueueFamilyProperties qp[16];
    get_qprops(devs[i], &qcnt, qp);
    for (uint32_t q = 0; q < qcnt; q++) {
      VkBool32 sup = VK_FALSE;
      get_surf_sup(devs[i], q, vk->surface, &sup);
      if ((qp[q].queueFlags & VK_QUEUE_GRAPHICS_BIT) && sup) {
        vk->phys = devs[i];
        vk->qfamily = q;
        VkPhysicalDeviceProperties dp;
        memset(&dp, 0, sizeof(dp));
        get_props(devs[i], &dp);
        snprintf(vk->dev_name, sizeof(vk->dev_name), "%s", dp.deviceName);
        break;
      }
    }
    if (vk->phys)
      break;
  }
  if (!vk->phys) {
    snprintf(err_buf, (size_t)err_len, "no Vulkan GPU with graphics+present queue");
    vk_wl_destroy(vk);
    return NULL;
  }

  float prio = 1.0f;
  VkDeviceQueueCreateInfo dqci = {
      VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO, NULL, 0, vk->qfamily, 1, &prio};
  const char *dev_exts[] = {"VK_KHR_swapchain"};
  VkDeviceCreateInfo dci;
  memset(&dci, 0, sizeof(dci));
  dci.sType = VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO;
  dci.queueCreateInfoCount = 1;
  dci.pQueueCreateInfos = &dqci;
  dci.enabledExtensionCount = 1;
  dci.ppEnabledExtensionNames = dev_exts;
  if (create_dev(vk->phys, &dci, NULL, &vk->device) != VK_SUCCESS) {
    snprintf(err_buf, (size_t)err_len, "vkCreateDevice failed");
    vk_wl_destroy(vk);
    return NULL;
  }

#define LOAD_DEV(field, sym) vk->field = (typeof(vk->field))vk->get_dev_proc(vk->device, sym)
  LOAD_DEV(destroy_device, "vkDestroyDevice");
  LOAD_DEV(device_wait_idle, "vkDeviceWaitIdle");
  LOAD_DEV(create_swapchain, "vkCreateSwapchainKHR");
  LOAD_DEV(destroy_swapchain, "vkDestroySwapchainKHR");
  LOAD_DEV(get_swapchain_images, "vkGetSwapchainImagesKHR");
  LOAD_DEV(acquire_next, "vkAcquireNextImageKHR");
  LOAD_DEV(queue_present, "vkQueuePresentKHR");
  LOAD_DEV(create_buf, "vkCreateBuffer");
  LOAD_DEV(destroy_buf, "vkDestroyBuffer");
  LOAD_DEV(get_buf_reqs, "vkGetBufferMemoryRequirements");
  LOAD_DEV(create_img, "vkCreateImage");
  LOAD_DEV(destroy_img, "vkDestroyImage");
  LOAD_DEV(get_img_reqs, "vkGetImageMemoryRequirements");
  LOAD_DEV(bind_img_mem, "vkBindImageMemory");
  LOAD_DEV(create_img_view, "vkCreateImageView");
  LOAD_DEV(destroy_img_view, "vkDestroyImageView");
  LOAD_DEV(alloc_mem, "vkAllocateMemory");
  LOAD_DEV(free_mem, "vkFreeMemory");
  LOAD_DEV(bind_buf_mem, "vkBindBufferMemory");
  LOAD_DEV(map_mem, "vkMapMemory");
  LOAD_DEV(unmap_mem, "vkUnmapMemory");
  LOAD_DEV(create_sampler, "vkCreateSampler");
  LOAD_DEV(destroy_sampler, "vkDestroySampler");
  LOAD_DEV(create_shader, "vkCreateShaderModule");
  LOAD_DEV(destroy_shader, "vkDestroyShaderModule");
  LOAD_DEV(create_desc_layout, "vkCreateDescriptorSetLayout");
  LOAD_DEV(destroy_desc_layout, "vkDestroyDescriptorSetLayout");
  LOAD_DEV(create_desc_pool, "vkCreateDescriptorPool");
  LOAD_DEV(destroy_desc_pool, "vkDestroyDescriptorPool");
  LOAD_DEV(alloc_desc_sets, "vkAllocateDescriptorSets");
  LOAD_DEV(update_desc_sets, "vkUpdateDescriptorSets");
  LOAD_DEV(create_render_pass, "vkCreateRenderPass");
  LOAD_DEV(destroy_render_pass, "vkDestroyRenderPass");
  LOAD_DEV(create_fb, "vkCreateFramebuffer");
  LOAD_DEV(destroy_fb, "vkDestroyFramebuffer");
  LOAD_DEV(create_pipe_layout, "vkCreatePipelineLayout");
  LOAD_DEV(destroy_pipe_layout, "vkDestroyPipelineLayout");
  LOAD_DEV(create_gfx_pipes, "vkCreateGraphicsPipelines");
  LOAD_DEV(destroy_pipe, "vkDestroyPipeline");
  LOAD_DEV(create_cmd_pool, "vkCreateCommandPool");
  LOAD_DEV(destroy_cmd_pool, "vkDestroyCommandPool");
  LOAD_DEV(alloc_cmd_bufs, "vkAllocateCommandBuffers");
  LOAD_DEV(reset_cmd_buf, "vkResetCommandBuffer");
  LOAD_DEV(begin_cmd_buf, "vkBeginCommandBuffer");
  LOAD_DEV(end_cmd_buf, "vkEndCommandBuffer");
  LOAD_DEV(cmd_barrier, "vkCmdPipelineBarrier");
  LOAD_DEV(cmd_copy_buf, "vkCmdCopyBuffer");
  LOAD_DEV(cmd_copy_buf_img, "vkCmdCopyBufferToImage");
  LOAD_DEV(cmd_blit_img, "vkCmdBlitImage");
  LOAD_DEV(cmd_begin_rp, "vkCmdBeginRenderPass");
  LOAD_DEV(cmd_end_rp, "vkCmdEndRenderPass");
  LOAD_DEV(cmd_bind_pipe, "vkCmdBindPipeline");
  LOAD_DEV(cmd_set_vp, "vkCmdSetViewport");
  LOAD_DEV(cmd_set_scissor, "vkCmdSetScissor");
  LOAD_DEV(cmd_bind_desc, "vkCmdBindDescriptorSets");
  LOAD_DEV(cmd_draw, "vkCmdDraw");
  LOAD_DEV(cmd_push_const, "vkCmdPushConstants");
  LOAD_DEV(create_sem, "vkCreateSemaphore");
  LOAD_DEV(destroy_sem, "vkDestroySemaphore");
  LOAD_DEV(create_fence, "vkCreateFence");
  LOAD_DEV(destroy_fence, "vkDestroyFence");
  LOAD_DEV(wait_fences, "vkWaitForFences");
  LOAD_DEV(reset_fences, "vkResetFences");
  LOAD_DEV(queue_submit, "vkQueueSubmit");
#undef LOAD_DEV

  PFN_vkGetDeviceQueue get_queue =
      (PFN_vkGetDeviceQueue)vk->get_dev_proc(vk->device, "vkGetDeviceQueue");
  get_queue(vk->device, vk->qfamily, 0, &vk->queue);

  VkCommandPoolCreateInfo cpci = {VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO, NULL,
                                  VK_COMMAND_POOL_CREATE_RESET_BIT, vk->qfamily};
  if (vk->create_cmd_pool(vk->device, &cpci, NULL, &vk->cmd_pool) != VK_SUCCESS) {
    snprintf(err_buf, (size_t)err_len, "vkCreateCommandPool failed");
    vk_wl_destroy(vk);
    return NULL;
  }

  VkCommandBufferAllocateInfo cbai = {VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO, NULL,
                                      vk->cmd_pool, VK_COMMAND_BUFFER_LEVEL_PRIMARY, 3};
  if (vk->alloc_cmd_bufs(vk->device, &cbai, vk->cmd_buf) != VK_SUCCESS) {
    snprintf(err_buf, (size_t)err_len, "vkAllocateCommandBuffers failed");
    vk_wl_destroy(vk);
    return NULL;
  }

  VkSemaphoreCreateInfo smci = {VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO, NULL, 0};
  VkFenceCreateInfo fci = {VK_STRUCTURE_TYPE_FENCE_CREATE_INFO, NULL, VK_FENCE_CREATE_SIGNALED_BIT};
  for (int i = 0; i < 3; i++) {
    vk->create_sem(vk->device, &smci, NULL, &vk->sem_avail[i]);
    vk->create_fence(vk->device, &fci, NULL, &vk->fence[i]);
  }
  for (int i = 0; i < 8; i++) {
    vk->create_sem(vk->device, &smci, NULL, &vk->sem_done[i]);
  }

  /* Initialize embedded SPIR-V 1.0 pipeline; fall back if unsupported. */
  if (vk_init_spirv_pipeline(vk)) {
    vk_init_sdf_pipeline(vk);
  }

  if (!vk_rebuild_swapchain(vk, width, height)) {
    snprintf(err_buf, (size_t)err_len, "vkCreateSwapchainKHR failed");
    vk_wl_destroy(vk);
    return NULL;
  }
  return vk;
}

void vk_wl_destroy(VkWaylandCtx *vk) {
  if (!vk)
    return;
  if (vk->device) {
    if (vk->device_wait_idle)
      vk->device_wait_idle(vk->device);
    vk_destroy_canvas_and_fbs(vk);
    vk_destroy_blur_targets(vk);
    if (vk->kawase_pipeline && vk->destroy_pipe)
      vk->destroy_pipe(vk->device, vk->kawase_pipeline, NULL);
    if (vk->kawase_pipe_layout && vk->destroy_pipe_layout)
      vk->destroy_pipe_layout(vk->device, vk->kawase_pipe_layout, NULL);
    if (vk->kawase_desc_pool && vk->destroy_desc_pool)
      vk->destroy_desc_pool(vk->device, vk->kawase_desc_pool, NULL);
    if (vk->kawase_desc_layout && vk->destroy_desc_layout)
      vk->destroy_desc_layout(vk->device, vk->kawase_desc_layout, NULL);
    if (vk->kawase_rp && vk->destroy_render_pass)
      vk->destroy_render_pass(vk->device, vk->kawase_rp, NULL);
    if (vk->sdf_pipeline && vk->destroy_pipe)
      vk->destroy_pipe(vk->device, vk->sdf_pipeline, NULL);
    if (vk->sdf_pipe_layout && vk->destroy_pipe_layout)
      vk->destroy_pipe_layout(vk->device, vk->sdf_pipe_layout, NULL);
    if (vk->sdf_desc_pool && vk->destroy_desc_pool)
      vk->destroy_desc_pool(vk->device, vk->sdf_desc_pool, NULL);
    if (vk->sdf_desc_layout && vk->destroy_desc_layout)
      vk->destroy_desc_layout(vk->device, vk->sdf_desc_layout, NULL);
    if (vk->font_view && vk->destroy_img_view)
      vk->destroy_img_view(vk->device, vk->font_view, NULL);
    if (vk->font_img && vk->destroy_img)
      vk->destroy_img(vk->device, vk->font_img, NULL);
    if (vk->font_mem && vk->free_mem)
      vk->free_mem(vk->device, vk->font_mem, NULL);
    if (vk->img_view && vk->destroy_img_view)
      vk->destroy_img_view(vk->device, vk->img_view, NULL);
    if (vk->img_tex && vk->destroy_img)
      vk->destroy_img(vk->device, vk->img_tex, NULL);
    if (vk->img_mem && vk->free_mem)
      vk->free_mem(vk->device, vk->img_mem, NULL);
    for (int k = 0; k < VK_MAX_IMG_SLOTS; k++) {
      if (vk->tex_cache[k].view && vk->destroy_img_view)
        vk->destroy_img_view(vk->device, vk->tex_cache[k].view, NULL);
      if (vk->tex_cache[k].img && vk->destroy_img)
        vk->destroy_img(vk->device, vk->tex_cache[k].img, NULL);
      if (vk->tex_cache[k].mem && vk->free_mem)
        vk->free_mem(vk->device, vk->tex_cache[k].mem, NULL);
    }
    if (vk->font_sampler && vk->destroy_sampler)
      vk->destroy_sampler(vk->device, vk->font_sampler, NULL);
    for (int i = 0; i < 3; i++) {
      if (vk->sdf_ptr[i] && vk->unmap_mem)
        vk->unmap_mem(vk->device, vk->sdf_mem[i]);
      if (vk->sdf_buf[i] && vk->destroy_buf)
        vk->destroy_buf(vk->device, vk->sdf_buf[i], NULL);
      if (vk->sdf_mem[i] && vk->free_mem)
        vk->free_mem(vk->device, vk->sdf_mem[i], NULL);
      if (vk->sdf_stage_ptr[i] && vk->unmap_mem)
        vk->unmap_mem(vk->device, vk->sdf_stage_mem[i]);
      if (vk->sdf_stage_buf[i] && vk->destroy_buf)
        vk->destroy_buf(vk->device, vk->sdf_stage_buf[i], NULL);
      if (vk->sdf_stage_mem[i] && vk->free_mem)
        vk->free_mem(vk->device, vk->sdf_stage_mem[i], NULL);
    }
    if (vk->pipeline && vk->destroy_pipe)
      vk->destroy_pipe(vk->device, vk->pipeline, NULL);
    if (vk->pipe_layout && vk->destroy_pipe_layout)
      vk->destroy_pipe_layout(vk->device, vk->pipe_layout, NULL);
    if (vk->render_pass_load && vk->destroy_render_pass)
      vk->destroy_render_pass(vk->device, vk->render_pass_load, NULL);
    if (vk->render_pass && vk->destroy_render_pass)
      vk->destroy_render_pass(vk->device, vk->render_pass, NULL);
    if (vk->desc_pool && vk->destroy_desc_pool)
      vk->destroy_desc_pool(vk->device, vk->desc_pool, NULL);
    if (vk->desc_layout && vk->destroy_desc_layout)
      vk->destroy_desc_layout(vk->device, vk->desc_layout, NULL);
    if (vk->sampler && vk->destroy_sampler)
      vk->destroy_sampler(vk->device, vk->sampler, NULL);
    for (int i = 0; i < 8; i++) {
      if (vk->sem_done[i] && vk->destroy_sem)
        vk->destroy_sem(vk->device, vk->sem_done[i], NULL);
    }
    for (int i = 0; i < 3; i++) {
      if (vk->fence[i] && vk->destroy_fence)
        vk->destroy_fence(vk->device, vk->fence[i], NULL);
      if (vk->sem_avail[i] && vk->destroy_sem)
        vk->destroy_sem(vk->device, vk->sem_avail[i], NULL);
      if (vk->staging_ptr[i] && vk->unmap_mem)
        vk->unmap_mem(vk->device, vk->staging_mem[i]);
      if (vk->staging_buf[i] && vk->destroy_buf)
        vk->destroy_buf(vk->device, vk->staging_buf[i], NULL);
      if (vk->staging_mem[i] && vk->free_mem)
        vk->free_mem(vk->device, vk->staging_mem[i], NULL);
    }
    if (vk->cmd_pool && vk->destroy_cmd_pool)
      vk->destroy_cmd_pool(vk->device, vk->cmd_pool, NULL);
    if (vk->swapchain && vk->destroy_swapchain)
      vk->destroy_swapchain(vk->device, vk->swapchain, NULL);
    if (vk->destroy_device)
      vk->destroy_device(vk->device, NULL);
  }
  if (vk->surface && vk->destroy_surface)
    vk->destroy_surface(vk->instance, vk->surface, NULL);
  if (vk->instance && vk->destroy_instance)
    vk->destroy_instance(vk->instance, NULL);
  if (vk->lib)
    dlclose(vk->lib);
  free(vk->cull_buf);
  free(vk);
}

int vk_wl_set_vsync(VkWaylandCtx *vk, int vsync) {
  if (!vk)
    return 0;
  int nv = vsync ? 1 : 0;
  if (vk->vsync == nv)
    return 1;
  vk->vsync = nv;
  return vk_rebuild_swapchain(vk, vk->width, vk->height);
}

int vk_wl_resize(VkWaylandCtx *vk, int width, int height) {
  if (!vk)
    return 0;
  if (width == vk->width && height == vk->height)
    return 1;
  return vk_rebuild_swapchain(vk, width, height);
}

const char *vk_wl_device_name(VkWaylandCtx *vk) { return vk ? vk->dev_name : ""; }

int vk_wl_has_spirv_pipeline(VkWaylandCtx *vk) { return (vk && vk->has_pipeline) ? 1 : 0; }

int vk_wl_has_sdf_pipeline(VkWaylandCtx *vk) { return (vk && vk->has_sdf_pipeline) ? 1 : 0; }

const char *vk_wl_mode_desc(VkWaylandCtx *vk) {
  if (!vk)
    return "none";
  const char *pipe = vk->has_sdf_pipeline ? "GPU-SDF" : (vk->has_pipeline ? "SPIR-V" : "blit");
  const char *mem = vk->has_sdf_pipeline
                        ? (vk->sdf_is_rebar ? (vk->has_kawase ? "+ReBAR+Kawase" : "+ReBAR")
                                            : (vk->sdf_is_device_local ? "+VRAM" : "+GTT"))
                        : "";
  const char *pm = vk->present_mode == VK_PRESENT_MODE_MAILBOX_KHR
                       ? "mailbox"
                       : (vk->present_mode == VK_PRESENT_MODE_IMMEDIATE_KHR ? "immediate" : "fifo");
  snprintf(vk->mode_desc, sizeof(vk->mode_desc), "%s%s+%s", pipe, mem, pm);
  return vk->mode_desc;
}
