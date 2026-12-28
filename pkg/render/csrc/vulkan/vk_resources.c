/* Vulkan 1.0 resource allocation, swapchain, Kawase blur, and texture cache. */
static uint32_t find_mem_type(VkWaylandCtx *vk, uint32_t type_bits, VkFlags req_props) {
  VkPhysicalDeviceMemoryProperties mp;
  memset(&mp, 0, sizeof(mp));
  vk->get_mem_props(vk->phys, &mp);
  for (uint32_t i = 0; i < mp.memoryTypeCount; i++) {
    if ((type_bits & (1u << i)) && ((mp.memoryTypes[i].propertyFlags & req_props) == req_props)) {
      return i;
    }
  }
  return ~0U;
}

static int vk_ensure_staging(VkWaylandCtx *vk, size_t need_bytes) {
  if (vk->staging_buf[0] && vk->staging_buf[1] && vk->staging_buf[2] &&
      vk->staging_size >= need_bytes)
    return 1;
  if (vk->device_wait_idle)
    vk->device_wait_idle(vk->device);
  size_t alloc_bytes = need_bytes + (need_bytes >> 2);
  if (alloc_bytes < 1024u * 1024u)
    alloc_bytes = 1024u * 1024u;
  need_bytes = alloc_bytes;
  for (int i = 0; i < 3; i++) {
    if (vk->staging_ptr[i]) {
      vk->unmap_mem(vk->device, vk->staging_mem[i]);
      vk->staging_ptr[i] = NULL;
    }
    if (vk->staging_buf[i]) {
      vk->destroy_buf(vk->device, vk->staging_buf[i], NULL);
      vk->staging_buf[i] = VK_NULL_HANDLE;
    }
    if (vk->staging_mem[i]) {
      vk->free_mem(vk->device, vk->staging_mem[i], NULL);
      vk->staging_mem[i] = VK_NULL_HANDLE;
    }

    VkBufferCreateInfo bci;
    memset(&bci, 0, sizeof(bci));
    bci.sType = VK_STRUCTURE_TYPE_BUFFER_CREATE_INFO;
    bci.size = (VkDeviceSize)need_bytes;
    bci.usage = VK_BUFFER_USAGE_TRANSFER_SRC;
    bci.sharingMode = VK_SHARING_MODE_EXCLUSIVE;
    if (vk->create_buf(vk->device, &bci, NULL, &vk->staging_buf[i]) != VK_SUCCESS)
      return 0;

    VkMemoryRequirements req;
    memset(&req, 0, sizeof(req));
    vk->get_buf_reqs(vk->device, vk->staging_buf[i], &req);
    uint32_t mtype = find_mem_type(
        vk, req.memoryTypeBits, VK_MEMORY_PROPERTY_HOST_VISIBLE | VK_MEMORY_PROPERTY_HOST_COHERENT);
    if (mtype == ~0U)
      return 0;

    VkMemoryAllocateInfo mai = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, NULL, req.size, mtype};
    if (vk->alloc_mem(vk->device, &mai, NULL, &vk->staging_mem[i]) != VK_SUCCESS)
      return 0;
    if (vk->bind_buf_mem(vk->device, vk->staging_buf[i], vk->staging_mem[i], 0) != VK_SUCCESS)
      return 0;
    if (vk->map_mem(vk->device, vk->staging_mem[i], 0, VK_WHOLE_SIZE, 0, &vk->staging_ptr[i]) !=
        VK_SUCCESS)
      return 0;
  }
  vk->staging_size = need_bytes;
  return 1;
}

static void vk_destroy_canvas_and_fbs(VkWaylandCtx *vk) {
  for (uint32_t i = 0; i < 8; i++) {
    if (vk->framebuffers[i] && vk->destroy_fb) {
      vk->destroy_fb(vk->device, vk->framebuffers[i], NULL);
      vk->framebuffers[i] = VK_NULL_HANDLE;
    }
    if (vk->image_views[i] && vk->destroy_img_view) {
      vk->destroy_img_view(vk->device, vk->image_views[i], NULL);
      vk->image_views[i] = VK_NULL_HANDLE;
    }
  }
  if (vk->canvas_view && vk->destroy_img_view) {
    vk->destroy_img_view(vk->device, vk->canvas_view, NULL);
    vk->canvas_view = VK_NULL_HANDLE;
  }
  if (vk->canvas_img && vk->destroy_img) {
    vk->destroy_img(vk->device, vk->canvas_img, NULL);
    vk->canvas_img = VK_NULL_HANDLE;
  }
  if (vk->canvas_mem && vk->free_mem) {
    vk->free_mem(vk->device, vk->canvas_mem, NULL);
    vk->canvas_mem = VK_NULL_HANDLE;
  }
  vk->canvas_initialized = 0;
}

static int vk_init_spirv_pipeline(VkWaylandCtx *vk) {
  if (!vk->create_shader || !vk->create_render_pass || !vk->create_gfx_pipes || !vk->create_sampler)
    return 0;

  /* RenderPass */
  VkAttachmentDescription att;
  memset(&att, 0, sizeof(att));
  att.format = vk->fmt;
  att.samples = VK_SAMPLE_COUNT_1_BIT;
  att.loadOp = VK_ATTACHMENT_LOAD_OP_CLEAR;
  att.storeOp = VK_ATTACHMENT_STORE_OP_STORE;
  att.stencilLoadOp = VK_ATTACHMENT_LOAD_OP_DONT_CARE;
  att.stencilStoreOp = VK_ATTACHMENT_STORE_OP_STORE;
  att.initialLayout = VK_IMAGE_LAYOUT_UNDEFINED;
  att.finalLayout = VK_IMAGE_LAYOUT_PRESENT_SRC_KHR;

  VkAttachmentReference color_ref = {0, VK_IMAGE_LAYOUT_COLOR_ATTACH_OPT};
  VkSubpassDescription sub;
  memset(&sub, 0, sizeof(sub));
  sub.pipelineBindPoint = VK_PIPELINE_BIND_POINT_GRAPHICS;
  sub.colorAttachmentCount = 1;
  sub.pColorAttachments = &color_ref;

  VkSubpassDependency dep;
  memset(&dep, 0, sizeof(dep));
  dep.srcSubpass = VK_SUBPASS_EXTERNAL;
  dep.dstSubpass = 0;
  dep.srcStageMask = VK_PIPELINE_STAGE_COLOR_ATTACH_OUT;
  dep.dstStageMask = VK_PIPELINE_STAGE_COLOR_ATTACH_OUT;
  dep.dstAccessMask = VK_ACCESS_COLOR_ATTACH_WRITE_BIT;

  VkRenderPassCreateInfo rpci;
  memset(&rpci, 0, sizeof(rpci));
  rpci.sType = VK_STRUCTURE_TYPE_RENDER_PASS_CREATE_INFO;
  rpci.attachmentCount = 1;
  rpci.pAttachments = &att;
  rpci.subpassCount = 1;
  rpci.pSubpasses = &sub;
  rpci.dependencyCount = 1;
  rpci.pDependencies = &dep;
  if (vk->create_render_pass(vk->device, &rpci, NULL, &vk->render_pass) != VK_SUCCESS)
    return 0;

  /* Preserving RenderPass (LOAD_OP_LOAD) for dirty-rect scissor updates */
  att.loadOp = VK_ATTACHMENT_LOAD_OP_LOAD;
  att.initialLayout = VK_IMAGE_LAYOUT_PRESENT_SRC_KHR;
  att.finalLayout = VK_IMAGE_LAYOUT_PRESENT_SRC_KHR;
  dep.dstAccessMask = VK_ACCESS_COLOR_ATTACH_READ_BIT | VK_ACCESS_COLOR_ATTACH_WRITE_BIT;
  vk->create_render_pass(vk->device, &rpci, NULL, &vk->render_pass_load);

  /* Sampler, DescriptorSetLayout, DescriptorPool, DescriptorSet */
  VkSamplerCreateInfo smci;
  memset(&smci, 0, sizeof(smci));
  smci.sType = VK_STRUCTURE_TYPE_SAMPLER_CREATE_INFO;
  smci.magFilter = VK_FILTER_NEAREST;
  smci.minFilter = VK_FILTER_NEAREST;
  smci.addressModeU = VK_SAMPLER_ADDRESS_CLAMP_EDGE;
  smci.addressModeV = VK_SAMPLER_ADDRESS_CLAMP_EDGE;
  smci.addressModeW = VK_SAMPLER_ADDRESS_CLAMP_EDGE;
  if (vk->create_sampler(vk->device, &smci, NULL, &vk->sampler) != VK_SUCCESS)
    return 0;

  VkDescriptorSetLayoutBinding bnd;
  memset(&bnd, 0, sizeof(bnd));
  bnd.binding = 0;
  bnd.descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP;
  bnd.descriptorCount = 1;
  bnd.stageFlags = VK_SHADER_STAGE_FRAGMENT_BIT;
  VkDescriptorSetLayoutCreateInfo dslci = {VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO,
                                           NULL, 0, 1, &bnd};
  if (vk->create_desc_layout(vk->device, &dslci, NULL, &vk->desc_layout) != VK_SUCCESS)
    return 0;

  VkDescriptorPoolSize dps = {VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP, 1};
  VkDescriptorPoolCreateInfo dpci = {
      VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO, NULL, 0, 1, 1, &dps};
  if (vk->create_desc_pool(vk->device, &dpci, NULL, &vk->desc_pool) != VK_SUCCESS)
    return 0;

  VkDescriptorSetAllocateInfo dsai = {VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO, NULL,
                                      vk->desc_pool, 1, &vk->desc_layout};
  if (vk->alloc_desc_sets(vk->device, &dsai, &vk->desc_set) != VK_SUCCESS)
    return 0;

  VkPipelineLayoutCreateInfo plci;
  memset(&plci, 0, sizeof(plci));
  plci.sType = VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO;
  plci.setLayoutCount = 1;
  plci.pSetLayouts = &vk->desc_layout;
  if (vk->create_pipe_layout(vk->device, &plci, NULL, &vk->pipe_layout) != VK_SUCCESS)
    return 0;

  /* Embedded SPIR-V 1.0 shader modules */
  VkShaderModule vert_mod = VK_NULL_HANDLE, frag_mod = VK_NULL_HANDLE;
  VkShaderModuleCreateInfo vsci = {VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO, NULL, 0,
                                   sizeof(vk_vert_spv), vk_vert_spv};
  VkShaderModuleCreateInfo fsci = {VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO, NULL, 0,
                                   sizeof(vk_frag_spv), vk_frag_spv};
  if (vk->create_shader(vk->device, &vsci, NULL, &vert_mod) != VK_SUCCESS)
    return 0;
  if (vk->create_shader(vk->device, &fsci, NULL, &frag_mod) != VK_SUCCESS) {
    vk->destroy_shader(vk->device, vert_mod, NULL);
    return 0;
  }

  VkPipelineShaderStageCreateInfo stages[2];
  memset(stages, 0, sizeof(stages));
  stages[0].sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO;
  stages[0].stage = VK_SHADER_STAGE_VERTEX_BIT;
  stages[0].module = vert_mod;
  stages[0].pName = "main";
  stages[1].sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO;
  stages[1].stage = VK_SHADER_STAGE_FRAGMENT_BIT;
  stages[1].module = frag_mod;
  stages[1].pName = "main";

  VkPipelineVertexInputStateCreateInfo vi = {
      VK_STRUCTURE_TYPE_PIPELINE_VERTEX_INPUT_STATE, NULL, 0, 0, NULL, 0, NULL};
  VkPipelineInputAssemblyStateCreateInfo ia = {VK_STRUCTURE_TYPE_PIPELINE_INPUT_ASSEMBLY_STATE,
                                               NULL, 0, VK_PRIMITIVE_TOPOLOGY_TRIANGLE_LIST,
                                               VK_FALSE};
  VkPipelineViewportStateCreateInfo vp = {
      VK_STRUCTURE_TYPE_PIPELINE_VIEWPORT_STATE, NULL, 0, 1, NULL, 1, NULL};
  VkPipelineRasterizationStateCreateInfo rs;
  memset(&rs, 0, sizeof(rs));
  rs.sType = VK_STRUCTURE_TYPE_PIPELINE_RASTERIZATION_STATE;
  rs.polygonMode = VK_POLYGON_MODE_FILL;
  rs.cullMode = VK_CULL_MODE_NONE;
  rs.frontFace = VK_FRONT_FACE_CLOCKWISE;
  rs.lineWidth = 1.0f;

  VkPipelineMultisampleStateCreateInfo ms;
  memset(&ms, 0, sizeof(ms));
  ms.sType = VK_STRUCTURE_TYPE_PIPELINE_MULTISAMPLE_STATE;
  ms.rasterizationSamples = VK_SAMPLE_COUNT_1_BIT;

  VkPipelineColorBlendAttachmentState cba;
  memset(&cba, 0, sizeof(cba));
  cba.colorWriteMask = 0xF;
  VkPipelineColorBlendStateCreateInfo cb;
  memset(&cb, 0, sizeof(cb));
  cb.sType = VK_STRUCTURE_TYPE_PIPELINE_COLOR_BLEND_STATE;
  cb.attachmentCount = 1;
  cb.pAttachments = &cba;

  int32_t dyn_states[2] = {VK_DYNAMIC_STATE_VIEWPORT, VK_DYNAMIC_STATE_SCISSOR};
  VkPipelineDynamicStateCreateInfo dyn = {VK_STRUCTURE_TYPE_PIPELINE_DYNAMIC_STATE, NULL, 0, 2,
                                          dyn_states};

  VkGraphicsPipelineCreateInfo gpci;
  memset(&gpci, 0, sizeof(gpci));
  gpci.sType = VK_STRUCTURE_TYPE_GRAPHICS_PIPELINE_CREATE_INFO;
  gpci.stageCount = 2;
  gpci.pStages = stages;
  gpci.pVertexInputState = &vi;
  gpci.pInputAssemblyState = &ia;
  gpci.pViewportState = &vp;
  gpci.pRasterizationState = &rs;
  gpci.pMultisampleState = &ms;
  gpci.pColorBlendState = &cb;
  gpci.pDynamicState = &dyn;
  gpci.layout = vk->pipe_layout;
  gpci.renderPass = vk->render_pass;

  VkResult pr = vk->create_gfx_pipes(vk->device, VK_NULL_HANDLE, 1, &gpci, NULL, &vk->pipeline);
  vk->destroy_shader(vk->device, vert_mod, NULL);
  vk->destroy_shader(vk->device, frag_mod, NULL);
  if (pr != VK_SUCCESS)
    return 0;

  vk->has_pipeline = 1;
  return 1;
}

static void vk_write_sdf_set(VkWaylandCtx *vk, VkDescriptorSet dst, int frame_slot,
                             VkImageView img_view) {
  if (!vk || !dst || !vk->update_desc_sets)
    return;
  VkWriteDescriptorSet writes[4];
  uint32_t wc = 0;
  VkDescriptorBufferInfo bi;
  VkDescriptorImageInfo ii;
  VkDescriptorImageInfo ii_img;
  VkDescriptorImageInfo ii_bd;
  if (vk->sdf_buf[frame_slot]) {
    bi.buffer = vk->sdf_buf[frame_slot];
    bi.offset = 0;
    bi.range = (VkDeviceSize)vk->sdf_size;
    memset(&writes[wc], 0, sizeof(VkWriteDescriptorSet));
    writes[wc].sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET;
    writes[wc].dstSet = dst;
    writes[wc].dstBinding = 0;
    writes[wc].descriptorCount = 1;
    writes[wc].descriptorType = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER;
    writes[wc].pBufferInfo = &bi;
    wc++;
  }
  if (vk->font_view && vk->font_sampler) {
    ii.sampler = vk->font_sampler;
    ii.imageView = vk->font_view;
    ii.imageLayout = VK_IMAGE_LAYOUT_SHADER_READ_OPT;
    memset(&writes[wc], 0, sizeof(VkWriteDescriptorSet));
    writes[wc].sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET;
    writes[wc].dstSet = dst;
    writes[wc].dstBinding = 1;
    writes[wc].descriptorCount = 1;
    writes[wc].descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP;
    writes[wc].pImageInfo = &ii;
    wc++;
  }
  if (img_view && vk->font_sampler) {
    ii_img.sampler = vk->font_sampler;
    ii_img.imageView = img_view;
    ii_img.imageLayout = VK_IMAGE_LAYOUT_SHADER_READ_OPT;
    memset(&writes[wc], 0, sizeof(VkWriteDescriptorSet));
    writes[wc].sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET;
    writes[wc].dstSet = dst;
    writes[wc].dstBinding = 2;
    writes[wc].descriptorCount = 1;
    writes[wc].descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP;
    writes[wc].pImageInfo = &ii_img;
    wc++;
  }
  if ((vk->blur_view[0] || vk->img_view) && vk->font_sampler) {
    ii_bd.sampler = vk->font_sampler;
    ii_bd.imageView = vk->blur_view[0] ? vk->blur_view[0] : vk->img_view;
    ii_bd.imageLayout = VK_IMAGE_LAYOUT_SHADER_READ_OPT;
    memset(&writes[wc], 0, sizeof(VkWriteDescriptorSet));
    writes[wc].sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET;
    writes[wc].dstSet = dst;
    writes[wc].dstBinding = 3;
    writes[wc].descriptorCount = 1;
    writes[wc].descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP;
    writes[wc].pImageInfo = &ii_bd;
    wc++;
  }
  if (wc > 0)
    vk->update_desc_sets(vk->device, wc, writes, 0, NULL);
}

static void vk_update_sdf_descriptors(VkWaylandCtx *vk) {
  if (!vk || !vk->update_desc_sets)
    return;
  for (int i = 0; i < 3; i++) {
    vk_write_sdf_set(vk, vk->sdf_desc_set[i], i, vk->img_view);
  }
  for (int k = 0; k < VK_MAX_IMG_SLOTS; k++) {
    if (!vk->tex_cache[k].view)
      continue;
    for (int i = 0; i < 3; i++) {
      vk_write_sdf_set(vk, vk->tex_cache[k].desc_set[i], i, vk->tex_cache[k].view);
    }
  }
}

static int vk_find_or_alloc_tex_slot(VkWaylandCtx *vk, uint32_t tid, int iw, int ih, uint32_t ver,
                                     int *out_need_upload) {
  *out_need_upload = 0;
  if (!vk || tid == 0 || iw <= 0 || ih <= 0)
    return -1;
  int idx = -1;
  int empty_idx = -1;
  for (int k = 0; k < VK_MAX_IMG_SLOTS; k++) {
    if (vk->tex_cache[k].tid == tid) {
      idx = k;
      break;
    }
    if (empty_idx < 0 && vk->tex_cache[k].tid == 0)
      empty_idx = k;
  }
  if (idx >= 0) {
    VkTexSlot *ts = &vk->tex_cache[idx];
    if (ts->img && ts->view && ts->w == iw && ts->h == ih) {
      if (!ts->initialized || ts->ver != ver)
        *out_need_upload = 1;
      return idx;
    }
  } else if (empty_idx >= 0) {
    idx = empty_idx;
  } else {
    idx = (int)(vk->tex_evict_cursor++ % VK_MAX_IMG_SLOTS);
  }

  VkTexSlot *ts = &vk->tex_cache[idx];
  if (vk->device_wait_idle)
    vk->device_wait_idle(vk->device);
  if (ts->view && vk->destroy_img_view) {
    vk->destroy_img_view(vk->device, ts->view, NULL);
    ts->view = VK_NULL_HANDLE;
  }
  if (ts->img && vk->destroy_img) {
    vk->destroy_img(vk->device, ts->img, NULL);
    ts->img = VK_NULL_HANDLE;
  }
  if (ts->mem && vk->free_mem) {
    vk->free_mem(vk->device, ts->mem, NULL);
    ts->mem = VK_NULL_HANDLE;
  }

  if (!ts->desc_set[0]) {
    VkDescriptorSetLayout layouts[3] = {vk->sdf_desc_layout, vk->sdf_desc_layout,
                                        vk->sdf_desc_layout};
    VkDescriptorSetAllocateInfo dsai = {VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO, NULL,
                                        vk->sdf_desc_pool, 3, layouts};
    if (vk->alloc_desc_sets(vk->device, &dsai, ts->desc_set) != VK_SUCCESS) {
      ts->tid = 0;
      return -1;
    }
  }

  VkImageCreateInfo ici;
  memset(&ici, 0, sizeof(ici));
  ici.sType = VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO;
  ici.imageType = VK_IMAGE_TYPE_2D;
  ici.format = VK_FORMAT_R8G8B8A8_UNORM;
  ici.extent.width = (uint32_t)iw;
  ici.extent.height = (uint32_t)ih;
  ici.extent.depth = 1;
  ici.mipLevels = 1;
  ici.arrayLayers = 1;
  ici.samples = VK_SAMPLE_COUNT_1_BIT;
  ici.tiling = VK_IMAGE_TILING_OPTIMAL;
  ici.usage = VK_IMAGE_USAGE_TRANSFER_DST | VK_IMAGE_USAGE_SAMPLED;
  ici.sharingMode = VK_SHARING_MODE_EXCLUSIVE;
  ici.initialLayout = VK_IMAGE_LAYOUT_UNDEFINED;
  if (vk->create_img(vk->device, &ici, NULL, &ts->img) != VK_SUCCESS) {
    ts->tid = 0;
    return -1;
  }

  VkMemoryRequirements req;
  memset(&req, 0, sizeof(req));
  vk->get_img_reqs(vk->device, ts->img, &req);
  uint32_t mtype = find_mem_type(vk, req.memoryTypeBits, VK_MEMORY_PROPERTY_DEVICE_LOCAL);
  if (mtype == ~0U)
    mtype = find_mem_type(vk, req.memoryTypeBits, 0);
  if (mtype == ~0U) {
    vk->destroy_img(vk->device, ts->img, NULL);
    ts->img = VK_NULL_HANDLE;
    ts->tid = 0;
    return -1;
  }

  VkMemoryAllocateInfo mai = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, NULL, req.size, mtype};
  if (vk->alloc_mem(vk->device, &mai, NULL, &ts->mem) != VK_SUCCESS ||
      vk->bind_img_mem(vk->device, ts->img, ts->mem, 0) != VK_SUCCESS) {
    if (ts->mem) {
      vk->free_mem(vk->device, ts->mem, NULL);
      ts->mem = VK_NULL_HANDLE;
    }
    vk->destroy_img(vk->device, ts->img, NULL);
    ts->img = VK_NULL_HANDLE;
    ts->tid = 0;
    return -1;
  }

  VkImageViewCreateInfo ivci;
  memset(&ivci, 0, sizeof(ivci));
  ivci.sType = VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO;
  ivci.image = ts->img;
  ivci.viewType = VK_IMAGE_VIEW_TYPE_2D;
  ivci.format = VK_FORMAT_R8G8B8A8_UNORM;
  ivci.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
  ivci.subresourceRange.levelCount = 1;
  ivci.subresourceRange.layerCount = 1;
  if (vk->create_img_view(vk->device, &ivci, NULL, &ts->view) != VK_SUCCESS) {
    vk->free_mem(vk->device, ts->mem, NULL);
    ts->mem = VK_NULL_HANDLE;
    vk->destroy_img(vk->device, ts->img, NULL);
    ts->img = VK_NULL_HANDLE;
    ts->tid = 0;
    return -1;
  }

  ts->tid = tid;
  ts->w = iw;
  ts->h = ih;
  ts->ver = 0;
  ts->initialized = 0;
  for (int i = 0; i < 3; i++) {
    vk_write_sdf_set(vk, ts->desc_set[i], i, ts->view);
  }
  *out_need_upload = 1;
  return idx;
}

static int vk_ensure_sdf_buffers(VkWaylandCtx *vk, size_t need_bytes) {
  if (vk->sdf_buf[0] && vk->sdf_buf[1] && vk->sdf_buf[2] && vk->sdf_size >= need_bytes)
    return 1;
  if (vk->device_wait_idle)
    vk->device_wait_idle(vk->device);
  size_t alloc_bytes = need_bytes + (need_bytes >> 1);
  if (alloc_bytes < 1024u * 1024u)
    alloc_bytes = 1024u * 1024u;
  vk->sdf_is_device_local = 0;
  vk->sdf_is_rebar = 0;
  for (int i = 0; i < 3; i++) {
    if (vk->sdf_ptr[i]) {
      vk->unmap_mem(vk->device, vk->sdf_mem[i]);
      vk->sdf_ptr[i] = NULL;
    }
    if (vk->sdf_buf[i]) {
      vk->destroy_buf(vk->device, vk->sdf_buf[i], NULL);
      vk->sdf_buf[i] = VK_NULL_HANDLE;
    }
    if (vk->sdf_mem[i]) {
      vk->free_mem(vk->device, vk->sdf_mem[i], NULL);
      vk->sdf_mem[i] = VK_NULL_HANDLE;
    }
    if (vk->sdf_stage_ptr[i]) {
      vk->unmap_mem(vk->device, vk->sdf_stage_mem[i]);
      vk->sdf_stage_ptr[i] = NULL;
    }
    if (vk->sdf_stage_buf[i]) {
      vk->destroy_buf(vk->device, vk->sdf_stage_buf[i], NULL);
      vk->sdf_stage_buf[i] = VK_NULL_HANDLE;
    }
    if (vk->sdf_stage_mem[i]) {
      vk->free_mem(vk->device, vk->sdf_stage_mem[i], NULL);
      vk->sdf_stage_mem[i] = VK_NULL_HANDLE;
    }

    VkBufferCreateInfo bci;
    memset(&bci, 0, sizeof(bci));
    bci.sType = VK_STRUCTURE_TYPE_BUFFER_CREATE_INFO;
    bci.size = (VkDeviceSize)alloc_bytes;
    bci.usage = VK_BUFFER_USAGE_STORAGE_BIT | VK_BUFFER_USAGE_TRANSFER_DST;
    bci.sharingMode = VK_SHARING_MODE_EXCLUSIVE;
    if (vk->create_buf(vk->device, &bci, NULL, &vk->sdf_buf[i]) != VK_SUCCESS)
      return 0;

    VkMemoryRequirements req;
    memset(&req, 0, sizeof(req));
    vk->get_buf_reqs(vk->device, vk->sdf_buf[i], &req);

    /* Prefer ReBAR / APU unified VRAM (DEVICE_LOCAL | HOST_VISIBLE | HOST_COHERENT). */
    uint32_t mtype =
        find_mem_type(vk, req.memoryTypeBits,
                      VK_MEMORY_PROPERTY_DEVICE_LOCAL | VK_MEMORY_PROPERTY_HOST_VISIBLE |
                          VK_MEMORY_PROPERTY_HOST_COHERENT);
    if (mtype != ~0U) {
      VkMemoryAllocateInfo mai = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, NULL, req.size, mtype};
      if (vk->alloc_mem(vk->device, &mai, NULL, &vk->sdf_mem[i]) == VK_SUCCESS &&
          vk->bind_buf_mem(vk->device, vk->sdf_buf[i], vk->sdf_mem[i], 0) == VK_SUCCESS &&
          vk->map_mem(vk->device, vk->sdf_mem[i], 0, VK_WHOLE_SIZE, 0, &vk->sdf_ptr[i]) ==
              VK_SUCCESS) {
        vk->sdf_is_device_local = 1;
        vk->sdf_is_rebar = 1;
        continue;
      }
      if (vk->sdf_mem[i]) {
        vk->free_mem(vk->device, vk->sdf_mem[i], NULL);
        vk->sdf_mem[i] = VK_NULL_HANDLE;
      }
      vk->sdf_ptr[i] = NULL;
    }

    /* Discrete GPU without ReBAR: DEVICE_LOCAL SSBO with HOST_VISIBLE staging buffer */
    uint32_t dev_mt = find_mem_type(vk, req.memoryTypeBits, VK_MEMORY_PROPERTY_DEVICE_LOCAL);
    if (dev_mt != ~0U && vk->cmd_copy_buf) {
      VkMemoryAllocateInfo mai = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, NULL, req.size, dev_mt};
      if (vk->alloc_mem(vk->device, &mai, NULL, &vk->sdf_mem[i]) == VK_SUCCESS &&
          vk->bind_buf_mem(vk->device, vk->sdf_buf[i], vk->sdf_mem[i], 0) == VK_SUCCESS) {
        VkBufferCreateInfo sbci = bci;
        sbci.usage = VK_BUFFER_USAGE_TRANSFER_SRC;
        if (vk->create_buf(vk->device, &sbci, NULL, &vk->sdf_stage_buf[i]) == VK_SUCCESS) {
          VkMemoryRequirements sreq;
          memset(&sreq, 0, sizeof(sreq));
          vk->get_buf_reqs(vk->device, vk->sdf_stage_buf[i], &sreq);
          uint32_t smt =
              find_mem_type(vk, sreq.memoryTypeBits,
                            VK_MEMORY_PROPERTY_HOST_VISIBLE | VK_MEMORY_PROPERTY_HOST_COHERENT);
          if (smt != ~0U) {
            VkMemoryAllocateInfo smai = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, NULL, sreq.size,
                                         smt};
            if (vk->alloc_mem(vk->device, &smai, NULL, &vk->sdf_stage_mem[i]) == VK_SUCCESS &&
                vk->bind_buf_mem(vk->device, vk->sdf_stage_buf[i], vk->sdf_stage_mem[i], 0) ==
                    VK_SUCCESS &&
                vk->map_mem(vk->device, vk->sdf_stage_mem[i], 0, VK_WHOLE_SIZE, 0,
                            &vk->sdf_stage_ptr[i]) == VK_SUCCESS) {
              vk->sdf_is_device_local = 1;
              vk->sdf_is_rebar = 0;
              continue;
            }
          }
        }
      }
      if (vk->sdf_stage_ptr[i]) {
        vk->unmap_mem(vk->device, vk->sdf_stage_mem[i]);
        vk->sdf_stage_ptr[i] = NULL;
      }
      if (vk->sdf_stage_buf[i]) {
        vk->destroy_buf(vk->device, vk->sdf_stage_buf[i], NULL);
        vk->sdf_stage_buf[i] = VK_NULL_HANDLE;
      }
      if (vk->sdf_stage_mem[i]) {
        vk->free_mem(vk->device, vk->sdf_stage_mem[i], NULL);
        vk->sdf_stage_mem[i] = VK_NULL_HANDLE;
      }
      if (vk->sdf_mem[i]) {
        vk->free_mem(vk->device, vk->sdf_mem[i], NULL);
        vk->sdf_mem[i] = VK_NULL_HANDLE;
      }
    }

    /* Fallback: HOST_VISIBLE | HOST_COHERENT */
    uint32_t host_mt = find_mem_type(
        vk, req.memoryTypeBits, VK_MEMORY_PROPERTY_HOST_VISIBLE | VK_MEMORY_PROPERTY_HOST_COHERENT);
    if (host_mt == ~0U)
      return 0;
    VkMemoryAllocateInfo mai = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, NULL, req.size, host_mt};
    if (vk->alloc_mem(vk->device, &mai, NULL, &vk->sdf_mem[i]) != VK_SUCCESS)
      return 0;
    if (vk->bind_buf_mem(vk->device, vk->sdf_buf[i], vk->sdf_mem[i], 0) != VK_SUCCESS)
      return 0;
    if (vk->map_mem(vk->device, vk->sdf_mem[i], 0, VK_WHOLE_SIZE, 0, &vk->sdf_ptr[i]) != VK_SUCCESS)
      return 0;
  }
  vk->sdf_size = alloc_bytes;
  vk_update_sdf_descriptors(vk);
  return 1;
}

static int vk_ensure_font_image(VkWaylandCtx *vk, int aw, int ah) {
  if (aw < 1)
    aw = 1;
  if (ah < 1)
    ah = 1;
  if (vk->font_img && vk->font_view && vk->font_w == aw && vk->font_h == ah)
    return 1;
  if (vk->device_wait_idle)
    vk->device_wait_idle(vk->device);
  if (vk->font_view && vk->destroy_img_view) {
    vk->destroy_img_view(vk->device, vk->font_view, NULL);
    vk->font_view = VK_NULL_HANDLE;
  }
  if (vk->font_img && vk->destroy_img) {
    vk->destroy_img(vk->device, vk->font_img, NULL);
    vk->font_img = VK_NULL_HANDLE;
  }
  if (vk->font_mem && vk->free_mem) {
    vk->free_mem(vk->device, vk->font_mem, NULL);
    vk->font_mem = VK_NULL_HANDLE;
  }

  VkImageCreateInfo ici;
  memset(&ici, 0, sizeof(ici));
  ici.sType = VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO;
  ici.imageType = VK_IMAGE_TYPE_2D;
  ici.format = VK_FORMAT_R8_UNORM;
  ici.extent.width = (uint32_t)aw;
  ici.extent.height = (uint32_t)ah;
  ici.extent.depth = 1;
  ici.mipLevels = 1;
  ici.arrayLayers = 1;
  ici.samples = VK_SAMPLE_COUNT_1_BIT;
  ici.tiling = VK_IMAGE_TILING_OPTIMAL;
  ici.usage = VK_IMAGE_USAGE_TRANSFER_DST | VK_IMAGE_USAGE_SAMPLED;
  ici.sharingMode = VK_SHARING_MODE_EXCLUSIVE;
  ici.initialLayout = VK_IMAGE_LAYOUT_UNDEFINED;
  if (vk->create_img(vk->device, &ici, NULL, &vk->font_img) != VK_SUCCESS)
    return 0;

  VkMemoryRequirements req;
  memset(&req, 0, sizeof(req));
  vk->get_img_reqs(vk->device, vk->font_img, &req);
  uint32_t mtype = find_mem_type(vk, req.memoryTypeBits, VK_MEMORY_PROPERTY_DEVICE_LOCAL);
  if (mtype == ~0U)
    mtype = find_mem_type(vk, req.memoryTypeBits, 0);
  if (mtype == ~0U)
    return 0;

  VkMemoryAllocateInfo mai = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, NULL, req.size, mtype};
  if (vk->alloc_mem(vk->device, &mai, NULL, &vk->font_mem) != VK_SUCCESS)
    return 0;
  if (vk->bind_img_mem(vk->device, vk->font_img, vk->font_mem, 0) != VK_SUCCESS)
    return 0;

  VkImageViewCreateInfo ivci;
  memset(&ivci, 0, sizeof(ivci));
  ivci.sType = VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO;
  ivci.image = vk->font_img;
  ivci.viewType = VK_IMAGE_VIEW_TYPE_2D;
  ivci.format = VK_FORMAT_R8_UNORM;
  ivci.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
  ivci.subresourceRange.levelCount = 1;
  ivci.subresourceRange.layerCount = 1;
  if (vk->create_img_view(vk->device, &ivci, NULL, &vk->font_view) != VK_SUCCESS)
    return 0;

  vk->font_w = aw;
  vk->font_h = ah;
  vk->font_initialized = 0;
  vk->font_ver = 0;
  vk_update_sdf_descriptors(vk);
  return 1;
}

static int vk_ensure_img_tex(VkWaylandCtx *vk, int iw, int ih) {
  if (iw < 1)
    iw = 1;
  if (ih < 1)
    ih = 1;
  if (vk->img_tex && vk->img_view && vk->img_w == iw && vk->img_h == ih)
    return 1;
  if (vk->device_wait_idle)
    vk->device_wait_idle(vk->device);
  if (vk->img_view && vk->destroy_img_view) {
    vk->destroy_img_view(vk->device, vk->img_view, NULL);
    vk->img_view = VK_NULL_HANDLE;
  }
  if (vk->img_tex && vk->destroy_img) {
    vk->destroy_img(vk->device, vk->img_tex, NULL);
    vk->img_tex = VK_NULL_HANDLE;
  }
  if (vk->img_mem && vk->free_mem) {
    vk->free_mem(vk->device, vk->img_mem, NULL);
    vk->img_mem = VK_NULL_HANDLE;
  }

  VkImageCreateInfo ici;
  memset(&ici, 0, sizeof(ici));
  ici.sType = VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO;
  ici.imageType = VK_IMAGE_TYPE_2D;
  ici.format = VK_FORMAT_R8G8B8A8_UNORM;
  ici.extent.width = (uint32_t)iw;
  ici.extent.height = (uint32_t)ih;
  ici.extent.depth = 1;
  ici.mipLevels = 1;
  ici.arrayLayers = 1;
  ici.samples = VK_SAMPLE_COUNT_1_BIT;
  ici.tiling = VK_IMAGE_TILING_OPTIMAL;
  ici.usage = VK_IMAGE_USAGE_TRANSFER_DST | VK_IMAGE_USAGE_SAMPLED;
  ici.sharingMode = VK_SHARING_MODE_EXCLUSIVE;
  ici.initialLayout = VK_IMAGE_LAYOUT_UNDEFINED;
  if (vk->create_img(vk->device, &ici, NULL, &vk->img_tex) != VK_SUCCESS)
    return 0;

  VkMemoryRequirements req;
  memset(&req, 0, sizeof(req));
  vk->get_img_reqs(vk->device, vk->img_tex, &req);
  uint32_t mtype = find_mem_type(vk, req.memoryTypeBits, VK_MEMORY_PROPERTY_DEVICE_LOCAL);
  if (mtype == ~0U)
    mtype = find_mem_type(vk, req.memoryTypeBits, 0);
  if (mtype == ~0U)
    return 0;

  VkMemoryAllocateInfo mai = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, NULL, req.size, mtype};
  if (vk->alloc_mem(vk->device, &mai, NULL, &vk->img_mem) != VK_SUCCESS)
    return 0;
  if (vk->bind_img_mem(vk->device, vk->img_tex, vk->img_mem, 0) != VK_SUCCESS)
    return 0;

  VkImageViewCreateInfo ivci;
  memset(&ivci, 0, sizeof(ivci));
  ivci.sType = VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO;
  ivci.image = vk->img_tex;
  ivci.viewType = VK_IMAGE_VIEW_TYPE_2D;
  ivci.format = VK_FORMAT_R8G8B8A8_UNORM;
  ivci.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
  ivci.subresourceRange.levelCount = 1;
  ivci.subresourceRange.layerCount = 1;
  if (vk->create_img_view(vk->device, &ivci, NULL, &vk->img_view) != VK_SUCCESS)
    return 0;

  vk->img_w = iw;
  vk->img_h = ih;
  vk->img_initialized = 0;
  vk->img_tid = 0;
  vk_update_sdf_descriptors(vk);
  return 1;
}

static void vk_destroy_blur_targets(VkWaylandCtx *vk) {
  if (!vk)
    return;
  for (int i = 0; i < 2; i++) {
    if (vk->blur_fb[i] && vk->destroy_fb)
      vk->destroy_fb(vk->device, vk->blur_fb[i], NULL);
    if (vk->blur_view[i] && vk->destroy_img_view)
      vk->destroy_img_view(vk->device, vk->blur_view[i], NULL);
    if (vk->blur_img[i] && vk->destroy_img)
      vk->destroy_img(vk->device, vk->blur_img[i], NULL);
    if (vk->blur_mem[i] && vk->free_mem)
      vk->free_mem(vk->device, vk->blur_mem[i], NULL);
    vk->blur_fb[i] = VK_NULL_HANDLE;
    vk->blur_view[i] = VK_NULL_HANDLE;
    vk->blur_img[i] = VK_NULL_HANDLE;
    vk->blur_mem[i] = VK_NULL_HANDLE;
  }
  vk->blur_w = 0;
  vk->blur_h = 0;
  vk->blur_initialized = 0;
}

static int vk_ensure_blur_targets(VkWaylandCtx *vk, int bw, int bh) {
  if (!vk || !vk->kawase_rp)
    return 0;
  if (bw < 2)
    bw = 2;
  if (bh < 2)
    bh = 2;
  if (vk->blur_img[0] && vk->blur_w == bw && vk->blur_h == bh)
    return 1;
  if (vk->device_wait_idle)
    vk->device_wait_idle(vk->device);
  vk_destroy_blur_targets(vk);

  for (int i = 0; i < 2; i++) {
    VkImageCreateInfo ici;
    memset(&ici, 0, sizeof(ici));
    ici.sType = VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO;
    ici.imageType = VK_IMAGE_TYPE_2D;
    ici.format = vk->fmt;
    ici.extent.width = (uint32_t)bw;
    ici.extent.height = (uint32_t)bh;
    ici.extent.depth = 1;
    ici.mipLevels = 1;
    ici.arrayLayers = 1;
    ici.samples = VK_SAMPLE_COUNT_1_BIT;
    ici.tiling = VK_IMAGE_TILING_OPTIMAL;
    ici.usage = VK_IMAGE_USAGE_COLOR_ATTACH | VK_IMAGE_USAGE_SAMPLED | VK_IMAGE_USAGE_TRANSFER_DST;
    ici.sharingMode = VK_SHARING_MODE_EXCLUSIVE;
    ici.initialLayout = VK_IMAGE_LAYOUT_UNDEFINED;
    if (vk->create_img(vk->device, &ici, NULL, &vk->blur_img[i]) != VK_SUCCESS) {
      vk_destroy_blur_targets(vk);
      return 0;
    }
    VkMemoryRequirements mr;
    vk->get_img_reqs(vk->device, vk->blur_img[i], &mr);
    int mt = find_mem_type(vk, mr.memoryTypeBits, VK_MEMORY_PROPERTY_DEVICE_LOCAL);
    if (mt < 0)
      mt = find_mem_type(vk, mr.memoryTypeBits, 0);
    if (mt < 0) {
      vk_destroy_blur_targets(vk);
      return 0;
    }
    VkMemoryAllocateInfo mai = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, NULL, mr.size,
                                (uint32_t)mt};
    if (vk->alloc_mem(vk->device, &mai, NULL, &vk->blur_mem[i]) != VK_SUCCESS) {
      vk_destroy_blur_targets(vk);
      return 0;
    }
    vk->bind_img_mem(vk->device, vk->blur_img[i], vk->blur_mem[i], 0);

    VkImageViewCreateInfo ivci;
    memset(&ivci, 0, sizeof(ivci));
    ivci.sType = VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO;
    ivci.image = vk->blur_img[i];
    ivci.viewType = VK_IMAGE_VIEW_TYPE_2D;
    ivci.format = vk->fmt;
    ivci.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
    ivci.subresourceRange.levelCount = 1;
    ivci.subresourceRange.layerCount = 1;
    if (vk->create_img_view(vk->device, &ivci, NULL, &vk->blur_view[i]) != VK_SUCCESS) {
      vk_destroy_blur_targets(vk);
      return 0;
    }

    VkFramebufferCreateInfo fbci;
    memset(&fbci, 0, sizeof(fbci));
    fbci.sType = VK_STRUCTURE_TYPE_FRAMEBUFFER_CREATE_INFO;
    fbci.renderPass = vk->kawase_rp;
    fbci.attachmentCount = 1;
    fbci.pAttachments = &vk->blur_view[i];
    fbci.width = (uint32_t)bw;
    fbci.height = (uint32_t)bh;
    fbci.layers = 1;
    if (vk->create_fb(vk->device, &fbci, NULL, &vk->blur_fb[i]) != VK_SUCCESS) {
      vk_destroy_blur_targets(vk);
      return 0;
    }
  }
  vk->blur_w = bw;
  vk->blur_h = bh;
  vk->blur_initialized = 0;

  if (vk->kawase_desc_set[0] && vk->kawase_desc_set[1] && vk->font_sampler) {
    for (int i = 0; i < 2; i++) {
      VkDescriptorImageInfo ii = {vk->font_sampler, vk->blur_view[i],
                                  VK_IMAGE_LAYOUT_SHADER_READ_OPT};
      VkWriteDescriptorSet w;
      memset(&w, 0, sizeof(w));
      w.sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET;
      w.dstSet = vk->kawase_desc_set[i];
      w.dstBinding = 0;
      w.descriptorCount = 1;
      w.descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP;
      w.pImageInfo = &ii;
      vk->update_desc_sets(vk->device, 1, &w, 0, NULL);
    }
  }
  vk_update_sdf_descriptors(vk);
  return 1;
}

static int vk_init_kawase_pipeline(VkWaylandCtx *vk) {
  if (!vk || !vk->font_sampler || !vk->cmd_push_const || !vk->cmd_blit_img)
    return 0;

  VkAttachmentDescription att;
  memset(&att, 0, sizeof(att));
  att.format = vk->fmt;
  att.samples = VK_SAMPLE_COUNT_1_BIT;
  att.loadOp = 2; /* VK_ATTACHMENT_LOAD_OP_DONT_CARE */
  att.storeOp = VK_ATTACHMENT_STORE_OP_STORE;
  att.stencilLoadOp = 2;
  att.stencilStoreOp = 1;
  att.initialLayout = VK_IMAGE_LAYOUT_UNDEFINED;
  att.finalLayout = VK_IMAGE_LAYOUT_SHADER_READ_OPT;

  VkAttachmentReference cref = {0, VK_IMAGE_LAYOUT_COLOR_ATTACH_OPT};
  VkSubpassDescription sp;
  memset(&sp, 0, sizeof(sp));
  sp.pipelineBindPoint = VK_PIPELINE_BIND_POINT_GRAPHICS;
  sp.colorAttachmentCount = 1;
  sp.pColorAttachments = &cref;

  VkSubpassDependency dep;
  memset(&dep, 0, sizeof(dep));
  dep.srcSubpass = 0;
  dep.dstSubpass = 0xFFFFFFFFu;
  dep.srcStageMask = VK_PIPELINE_STAGE_COLOR_ATTACH_OUT;
  dep.dstStageMask = VK_PIPELINE_STAGE_FRAGMENT_SHADER;
  dep.srcAccessMask = VK_ACCESS_COLOR_ATTACH_WRITE_BIT;
  dep.dstAccessMask = VK_ACCESS_SHADER_READ_BIT;

  VkRenderPassCreateInfo rpci;
  memset(&rpci, 0, sizeof(rpci));
  rpci.sType = VK_STRUCTURE_TYPE_RENDER_PASS_CREATE_INFO;
  rpci.attachmentCount = 1;
  rpci.pAttachments = &att;
  rpci.subpassCount = 1;
  rpci.pSubpasses = &sp;
  rpci.dependencyCount = 1;
  rpci.pDependencies = &dep;
  if (vk->create_render_pass(vk->device, &rpci, NULL, &vk->kawase_rp) != VK_SUCCESS)
    return 0;

  VkDescriptorSetLayoutBinding bnd;
  memset(&bnd, 0, sizeof(bnd));
  bnd.binding = 0;
  bnd.descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP;
  bnd.descriptorCount = 1;
  bnd.stageFlags = VK_SHADER_STAGE_FRAGMENT_BIT;
  VkDescriptorSetLayoutCreateInfo dslci = {VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO,
                                           NULL, 0, 1, &bnd};
  if (vk->create_desc_layout(vk->device, &dslci, NULL, &vk->kawase_desc_layout) != VK_SUCCESS)
    return 0;

  VkDescriptorPoolSize dps = {VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP, 2};
  VkDescriptorPoolCreateInfo dpci = {
      VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO, NULL, 0, 2, 1, &dps};
  if (vk->create_desc_pool(vk->device, &dpci, NULL, &vk->kawase_desc_pool) != VK_SUCCESS)
    return 0;

  VkDescriptorSetLayout layouts[2] = {vk->kawase_desc_layout, vk->kawase_desc_layout};
  VkDescriptorSetAllocateInfo dsai = {VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO, NULL,
                                      vk->kawase_desc_pool, 2, layouts};
  if (vk->alloc_desc_sets(vk->device, &dsai, vk->kawase_desc_set) != VK_SUCCESS)
    return 0;

  VkPushConstantRange pcr = {VK_SHADER_STAGE_FRAGMENT_BIT, 0, 16};
  VkPipelineLayoutCreateInfo plci;
  memset(&plci, 0, sizeof(plci));
  plci.sType = VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO;
  plci.setLayoutCount = 1;
  plci.pSetLayouts = &vk->kawase_desc_layout;
  plci.pushConstantRangeCount = 1;
  plci.pPushConstantRanges = &pcr;
  if (vk->create_pipe_layout(vk->device, &plci, NULL, &vk->kawase_pipe_layout) != VK_SUCCESS)
    return 0;

  VkShaderModule vm = VK_NULL_HANDLE, fm = VK_NULL_HANDLE;
  VkShaderModuleCreateInfo vsci = {VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO, NULL, 0,
                                   sizeof(vk_kawase_vert_spv), vk_kawase_vert_spv};
  VkShaderModuleCreateInfo fsci = {VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO, NULL, 0,
                                   sizeof(vk_kawase_frag_spv), vk_kawase_frag_spv};
  if (vk->create_shader(vk->device, &vsci, NULL, &vm) != VK_SUCCESS)
    return 0;
  if (vk->create_shader(vk->device, &fsci, NULL, &fm) != VK_SUCCESS) {
    vk->destroy_shader(vk->device, vm, NULL);
    return 0;
  }

  VkPipelineShaderStageCreateInfo stages[2];
  memset(stages, 0, sizeof(stages));
  stages[0].sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO;
  stages[0].stage = VK_SHADER_STAGE_VERTEX_BIT;
  stages[0].module = vm;
  stages[0].pName = "main";
  stages[1].sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO;
  stages[1].stage = VK_SHADER_STAGE_FRAGMENT_BIT;
  stages[1].module = fm;
  stages[1].pName = "main";

  VkPipelineVertexInputStateCreateInfo vi = {
      VK_STRUCTURE_TYPE_PIPELINE_VERTEX_INPUT_STATE, NULL, 0, 0, NULL, 0, NULL};
  VkPipelineInputAssemblyStateCreateInfo ia = {VK_STRUCTURE_TYPE_PIPELINE_INPUT_ASSEMBLY_STATE,
                                               NULL, 0, VK_PRIMITIVE_TOPOLOGY_TRIANGLE_LIST,
                                               VK_FALSE};
  VkPipelineViewportStateCreateInfo vp = {
      VK_STRUCTURE_TYPE_PIPELINE_VIEWPORT_STATE, NULL, 0, 1, NULL, 1, NULL};
  VkPipelineRasterizationStateCreateInfo rs;
  memset(&rs, 0, sizeof(rs));
  rs.sType = VK_STRUCTURE_TYPE_PIPELINE_RASTERIZATION_STATE;
  rs.polygonMode = VK_POLYGON_MODE_FILL;
  rs.cullMode = VK_CULL_MODE_NONE;
  rs.frontFace = VK_FRONT_FACE_CLOCKWISE;
  rs.lineWidth = 1.0f;

  VkPipelineMultisampleStateCreateInfo ms;
  memset(&ms, 0, sizeof(ms));
  ms.sType = VK_STRUCTURE_TYPE_PIPELINE_MULTISAMPLE_STATE;
  ms.rasterizationSamples = VK_SAMPLE_COUNT_1_BIT;

  VkPipelineColorBlendAttachmentState cba;
  memset(&cba, 0, sizeof(cba));
  cba.blendEnable = VK_FALSE;
  cba.colorWriteMask = 0xF;

  VkPipelineColorBlendStateCreateInfo cb;
  memset(&cb, 0, sizeof(cb));
  cb.sType = VK_STRUCTURE_TYPE_PIPELINE_COLOR_BLEND_STATE;
  cb.attachmentCount = 1;
  cb.pAttachments = &cba;

  int32_t dyn_states[2] = {VK_DYNAMIC_STATE_VIEWPORT, VK_DYNAMIC_STATE_SCISSOR};
  VkPipelineDynamicStateCreateInfo dyn = {VK_STRUCTURE_TYPE_PIPELINE_DYNAMIC_STATE, NULL, 0, 2,
                                          dyn_states};

  VkGraphicsPipelineCreateInfo gpci;
  memset(&gpci, 0, sizeof(gpci));
  gpci.sType = VK_STRUCTURE_TYPE_GRAPHICS_PIPELINE_CREATE_INFO;
  gpci.stageCount = 2;
  gpci.pStages = stages;
  gpci.pVertexInputState = &vi;
  gpci.pInputAssemblyState = &ia;
  gpci.pViewportState = &vp;
  gpci.pRasterizationState = &rs;
  gpci.pMultisampleState = &ms;
  gpci.pColorBlendState = &cb;
  gpci.pDynamicState = &dyn;
  gpci.layout = vk->kawase_pipe_layout;
  gpci.renderPass = vk->kawase_rp;

  VkResult pr =
      vk->create_gfx_pipes(vk->device, VK_NULL_HANDLE, 1, &gpci, NULL, &vk->kawase_pipeline);
  vk->destroy_shader(vk->device, vm, NULL);
  vk->destroy_shader(vk->device, fm, NULL);
  if (pr != VK_SUCCESS)
    return 0;

  if (!vk_ensure_blur_targets(vk, (vk->width + 1) / 2, (vk->height + 1) / 2))
    return 0;
  vk->has_kawase = 1;
  return 1;
}

static int vk_init_sdf_pipeline(VkWaylandCtx *vk) {
  if (!vk->has_pipeline || !vk->render_pass || !vk->cmd_push_const)
    return 0;

  VkSamplerCreateInfo smci;
  memset(&smci, 0, sizeof(smci));
  smci.sType = VK_STRUCTURE_TYPE_SAMPLER_CREATE_INFO;
  smci.magFilter = VK_FILTER_LINEAR;
  smci.minFilter = VK_FILTER_LINEAR;
  smci.addressModeU = VK_SAMPLER_ADDRESS_CLAMP_EDGE;
  smci.addressModeV = VK_SAMPLER_ADDRESS_CLAMP_EDGE;
  smci.addressModeW = VK_SAMPLER_ADDRESS_CLAMP_EDGE;
  if (vk->create_sampler(vk->device, &smci, NULL, &vk->font_sampler) != VK_SUCCESS)
    return 0;

  VkDescriptorSetLayoutBinding bnds[4];
  memset(bnds, 0, sizeof(bnds));
  bnds[0].binding = 0;
  bnds[0].descriptorType = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER;
  bnds[0].descriptorCount = 1;
  bnds[0].stageFlags = VK_SHADER_STAGE_VERTEX_BIT;
  bnds[1].binding = 1;
  bnds[1].descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP;
  bnds[1].descriptorCount = 1;
  bnds[1].stageFlags = VK_SHADER_STAGE_FRAGMENT_BIT;
  bnds[2].binding = 2;
  bnds[2].descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP;
  bnds[2].descriptorCount = 1;
  bnds[2].stageFlags = VK_SHADER_STAGE_FRAGMENT_BIT;
  bnds[3].binding = 3;
  bnds[3].descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP;
  bnds[3].descriptorCount = 1;
  bnds[3].stageFlags = VK_SHADER_STAGE_FRAGMENT_BIT;
  VkDescriptorSetLayoutCreateInfo dslci = {VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO,
                                           NULL, 0, 4, bnds};
  if (vk->create_desc_layout(vk->device, &dslci, NULL, &vk->sdf_desc_layout) != VK_SUCCESS)
    return 0;

  VkDescriptorPoolSize dps[2] = {
      {VK_DESCRIPTOR_TYPE_STORAGE_BUFFER, 3u * (1u + VK_MAX_IMG_SLOTS)},
      {VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP, 9u * (1u + VK_MAX_IMG_SLOTS)}};
  VkDescriptorPoolCreateInfo dpci = {
      VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO, NULL, 0, 3u * (1u + VK_MAX_IMG_SLOTS), 2, dps};
  if (vk->create_desc_pool(vk->device, &dpci, NULL, &vk->sdf_desc_pool) != VK_SUCCESS)
    return 0;

  VkDescriptorSetLayout layouts[3] = {vk->sdf_desc_layout, vk->sdf_desc_layout,
                                      vk->sdf_desc_layout};
  VkDescriptorSetAllocateInfo dsai = {VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO, NULL,
                                      vk->sdf_desc_pool, 3, layouts};
  if (vk->alloc_desc_sets(vk->device, &dsai, vk->sdf_desc_set) != VK_SUCCESS)
    return 0;

  VkPushConstantRange pcr = {VK_SHADER_STAGE_VERTEX_BIT, 0, 8};
  VkPipelineLayoutCreateInfo plci;
  memset(&plci, 0, sizeof(plci));
  plci.sType = VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO;
  plci.setLayoutCount = 1;
  plci.pSetLayouts = &vk->sdf_desc_layout;
  plci.pushConstantRangeCount = 1;
  plci.pPushConstantRanges = &pcr;
  if (vk->create_pipe_layout(vk->device, &plci, NULL, &vk->sdf_pipe_layout) != VK_SUCCESS)
    return 0;

  VkShaderModule vert_mod = VK_NULL_HANDLE, frag_mod = VK_NULL_HANDLE;
  VkShaderModuleCreateInfo vsci = {VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO, NULL, 0,
                                   sizeof(vk_sdf_vert_spv), vk_sdf_vert_spv};
  VkShaderModuleCreateInfo fsci = {VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO, NULL, 0,
                                   sizeof(vk_sdf_frag_spv), vk_sdf_frag_spv};
  if (vk->create_shader(vk->device, &vsci, NULL, &vert_mod) != VK_SUCCESS)
    return 0;
  if (vk->create_shader(vk->device, &fsci, NULL, &frag_mod) != VK_SUCCESS) {
    vk->destroy_shader(vk->device, vert_mod, NULL);
    return 0;
  }

  VkPipelineShaderStageCreateInfo stages[2];
  memset(stages, 0, sizeof(stages));
  stages[0].sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO;
  stages[0].stage = VK_SHADER_STAGE_VERTEX_BIT;
  stages[0].module = vert_mod;
  stages[0].pName = "main";
  stages[1].sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO;
  stages[1].stage = VK_SHADER_STAGE_FRAGMENT_BIT;
  stages[1].module = frag_mod;
  stages[1].pName = "main";

  VkPipelineVertexInputStateCreateInfo vi = {
      VK_STRUCTURE_TYPE_PIPELINE_VERTEX_INPUT_STATE, NULL, 0, 0, NULL, 0, NULL};
  VkPipelineInputAssemblyStateCreateInfo ia = {VK_STRUCTURE_TYPE_PIPELINE_INPUT_ASSEMBLY_STATE,
                                               NULL, 0, VK_PRIMITIVE_TOPOLOGY_TRIANGLE_LIST,
                                               VK_FALSE};
  VkPipelineViewportStateCreateInfo vp = {
      VK_STRUCTURE_TYPE_PIPELINE_VIEWPORT_STATE, NULL, 0, 1, NULL, 1, NULL};
  VkPipelineRasterizationStateCreateInfo rs;
  memset(&rs, 0, sizeof(rs));
  rs.sType = VK_STRUCTURE_TYPE_PIPELINE_RASTERIZATION_STATE;
  rs.polygonMode = VK_POLYGON_MODE_FILL;
  rs.cullMode = VK_CULL_MODE_NONE;
  rs.frontFace = VK_FRONT_FACE_CLOCKWISE;
  rs.lineWidth = 1.0f;

  VkPipelineMultisampleStateCreateInfo ms;
  memset(&ms, 0, sizeof(ms));
  ms.sType = VK_STRUCTURE_TYPE_PIPELINE_MULTISAMPLE_STATE;
  ms.rasterizationSamples = VK_SAMPLE_COUNT_1_BIT;

  VkPipelineColorBlendAttachmentState cba;
  memset(&cba, 0, sizeof(cba));
  cba.blendEnable = VK_TRUE;
  cba.srcColorBlendFactor = VK_BLEND_FACTOR_SRC_ALPHA;
  cba.dstColorBlendFactor = VK_BLEND_FACTOR_ONE_MINUS_SRC_ALPHA;
  cba.colorBlendOp = VK_BLEND_OP_ADD;
  cba.srcAlphaBlendFactor = VK_BLEND_FACTOR_ONE;
  cba.dstAlphaBlendFactor = VK_BLEND_FACTOR_ONE_MINUS_SRC_ALPHA;
  cba.alphaBlendOp = VK_BLEND_OP_ADD;
  cba.colorWriteMask = 0xF;

  VkPipelineColorBlendStateCreateInfo cb;
  memset(&cb, 0, sizeof(cb));
  cb.sType = VK_STRUCTURE_TYPE_PIPELINE_COLOR_BLEND_STATE;
  cb.attachmentCount = 1;
  cb.pAttachments = &cba;

  int32_t dyn_states[2] = {VK_DYNAMIC_STATE_VIEWPORT, VK_DYNAMIC_STATE_SCISSOR};
  VkPipelineDynamicStateCreateInfo dyn = {VK_STRUCTURE_TYPE_PIPELINE_DYNAMIC_STATE, NULL, 0, 2,
                                          dyn_states};

  VkGraphicsPipelineCreateInfo gpci;
  memset(&gpci, 0, sizeof(gpci));
  gpci.sType = VK_STRUCTURE_TYPE_GRAPHICS_PIPELINE_CREATE_INFO;
  gpci.stageCount = 2;
  gpci.pStages = stages;
  gpci.pVertexInputState = &vi;
  gpci.pInputAssemblyState = &ia;
  gpci.pViewportState = &vp;
  gpci.pRasterizationState = &rs;
  gpci.pMultisampleState = &ms;
  gpci.pColorBlendState = &cb;
  gpci.pDynamicState = &dyn;
  gpci.layout = vk->sdf_pipe_layout;
  gpci.renderPass = vk->render_pass;

  VkResult pr = vk->create_gfx_pipes(vk->device, VK_NULL_HANDLE, 1, &gpci, NULL, &vk->sdf_pipeline);
  vk->destroy_shader(vk->device, vert_mod, NULL);
  vk->destroy_shader(vk->device, frag_mod, NULL);
  if (pr != VK_SUCCESS)
    return 0;

  if (!vk_ensure_sdf_buffers(vk, 1024u * 1024u))
    return 0;
  if (!vk_ensure_font_image(vk, 1, 1))
    return 0;
  if (!vk_ensure_img_tex(vk, 1, 1))
    return 0;
  vk_init_kawase_pipeline(vk);

  vk->has_sdf_pipeline = 1;
  return 1;
}

static int vk_rebuild_swapchain(VkWaylandCtx *vk, int w, int h) {
  if (w < 1)
    w = 1;
  if (h < 1)
    h = 1;
  vk->device_wait_idle(vk->device);
  vk_destroy_canvas_and_fbs(vk);

  VkSurfaceCapabilitiesKHR caps;
  memset(&caps, 0, sizeof(caps));
  if (vk->get_surf_caps(vk->phys, vk->surface, &caps) != VK_SUCCESS)
    return 0;

  VkExtent2D ext;
  if (caps.currentExtent.width != 0xFFFFFFFFu && caps.currentExtent.width > 0) {
    ext = caps.currentExtent;
  } else {
    ext.width = (uint32_t)w;
    ext.height = (uint32_t)h;
    if (ext.width < caps.minImageExtent.width)
      ext.width = caps.minImageExtent.width;
    if (ext.width > caps.maxImageExtent.width)
      ext.width = caps.maxImageExtent.width;
    if (ext.height < caps.minImageExtent.height)
      ext.height = caps.minImageExtent.height;
    if (ext.height > caps.maxImageExtent.height)
      ext.height = caps.maxImageExtent.height;
  }

  uint32_t min_imgs = vk->vsync ? caps.minImageCount : (caps.minImageCount + 1);
  if (!vk->vsync && min_imgs < 4)
    min_imgs = 4;
  if (caps.maxImageCount > 0 && min_imgs > caps.maxImageCount)
    min_imgs = caps.maxImageCount;

  int32_t chosen_mode = VK_PRESENT_MODE_FIFO_KHR;
  if (!vk->vsync) {
    uint32_t mcnt = 0;
    vk->get_surf_modes(vk->phys, vk->surface, &mcnt, NULL);
    if (mcnt > 0) {
      if (mcnt > 16)
        mcnt = 16;
      int32_t modes[16];
      vk->get_surf_modes(vk->phys, vk->surface, &mcnt, modes);
      for (uint32_t i = 0; i < mcnt; i++) {
        if (modes[i] == VK_PRESENT_MODE_MAILBOX_KHR) {
          chosen_mode = modes[i];
          break;
        }
        if (modes[i] == VK_PRESENT_MODE_IMMEDIATE_KHR)
          chosen_mode = modes[i];
      }
    }
  }
  vk->present_mode = chosen_mode;

  VkSwapchainKHR old_sc = vk->swapchain;
  VkSwapchainCreateInfoKHR sci;
  memset(&sci, 0, sizeof(sci));
  sci.sType = VK_STRUCTURE_TYPE_SWAPCHAIN_CREATE_INFO_KHR;
  sci.surface = vk->surface;
  sci.minImageCount = min_imgs;
  sci.imageFormat = vk->fmt;
  sci.imageColorSpace = VK_COLOR_SPACE_SRGB_NONLINEAR;
  sci.imageExtent = ext;
  sci.imageArrayLayers = 1;
  sci.imageUsage = VK_IMAGE_USAGE_COLOR_ATTACH | VK_IMAGE_USAGE_TRANSFER_DST;
  vk->swapchain_can_copy = 0;
  if (caps.supportedUsageFlags & VK_IMAGE_USAGE_TRANSFER_SRC) {
    sci.imageUsage |= VK_IMAGE_USAGE_TRANSFER_SRC;
    vk->swapchain_can_copy = 1;
  }
  sci.imageSharingMode = VK_SHARING_MODE_EXCLUSIVE;
  sci.preTransform = caps.currentTransform ? caps.currentTransform : VK_SURFACE_TRANSFORM_IDENTITY;
  sci.compositeAlpha = VK_COMPOSITE_ALPHA_OPAQUE_BIT;
  sci.presentMode = chosen_mode;
  sci.clipped = VK_TRUE;
  sci.oldSwapchain = old_sc;

  VkSwapchainKHR new_sc = VK_NULL_HANDLE;
  if (vk->create_swapchain(vk->device, &sci, NULL, &new_sc) != VK_SUCCESS)
    return 0;
  if (old_sc)
    vk->destroy_swapchain(vk->device, old_sc, NULL);
  vk->swapchain = new_sc;

  uint32_t icnt = 0;
  vk->get_swapchain_images(vk->device, vk->swapchain, &icnt, NULL);
  if (icnt > 8)
    icnt = 8;
  vk->get_swapchain_images(vk->device, vk->swapchain, &icnt, vk->images);
  vk->image_count = icnt;
  vk->width = (int)ext.width;
  vk->height = (int)ext.height;
  memset(vk->swap_img_gen, 0, sizeof(vk->swap_img_gen));
  vk->frame_gen = 0;

  if (vk->has_pipeline) {
    /* Create swapchain ImageViews + Framebuffers */
    int ok = 1;
    for (uint32_t i = 0; i < vk->image_count; i++) {
      VkImageViewCreateInfo ivci;
      memset(&ivci, 0, sizeof(ivci));
      ivci.sType = VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO;
      ivci.image = vk->images[i];
      ivci.viewType = VK_IMAGE_VIEW_TYPE_2D;
      ivci.format = vk->fmt;
      ivci.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
      ivci.subresourceRange.levelCount = 1;
      ivci.subresourceRange.layerCount = 1;
      if (vk->create_img_view(vk->device, &ivci, NULL, &vk->image_views[i]) != VK_SUCCESS) {
        ok = 0;
        break;
      }

      VkFramebufferCreateInfo fbci;
      memset(&fbci, 0, sizeof(fbci));
      fbci.sType = VK_STRUCTURE_TYPE_FRAMEBUFFER_CREATE_INFO;
      fbci.renderPass = vk->render_pass;
      fbci.attachmentCount = 1;
      fbci.pAttachments = &vk->image_views[i];
      fbci.width = ext.width;
      fbci.height = ext.height;
      fbci.layers = 1;
      if (vk->create_fb(vk->device, &fbci, NULL, &vk->framebuffers[i]) != VK_SUCCESS) {
        ok = 0;
        break;
      }
    }

    /* Create persistent GPU canvas VkImage only when CPU-upload SPIR-V fallback is needed */
    if (ok && !vk->has_sdf_pipeline) {
      VkImageCreateInfo ici;
      memset(&ici, 0, sizeof(ici));
      ici.sType = VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO;
      ici.imageType = VK_IMAGE_TYPE_2D;
      ici.format = vk->fmt;
      ici.extent.width = ext.width;
      ici.extent.height = ext.height;
      ici.extent.depth = 1;
      ici.mipLevels = 1;
      ici.arrayLayers = 1;
      ici.samples = VK_SAMPLE_COUNT_1_BIT;
      ici.tiling = VK_IMAGE_TILING_OPTIMAL;
      ici.usage = VK_IMAGE_USAGE_TRANSFER_DST | VK_IMAGE_USAGE_SAMPLED;
      ici.sharingMode = VK_SHARING_MODE_EXCLUSIVE;
      ici.initialLayout = VK_IMAGE_LAYOUT_UNDEFINED;
      if (vk->create_img(vk->device, &ici, NULL, &vk->canvas_img) == VK_SUCCESS) {
        VkMemoryRequirements req;
        memset(&req, 0, sizeof(req));
        vk->get_img_reqs(vk->device, vk->canvas_img, &req);
        uint32_t mt = find_mem_type(vk, req.memoryTypeBits, VK_MEMORY_PROPERTY_DEVICE_LOCAL);
        if (mt == ~0U)
          mt = find_mem_type(vk, req.memoryTypeBits, 0);
        VkMemoryAllocateInfo mai = {VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, NULL, req.size, mt};
        if (mt != ~0U && vk->alloc_mem(vk->device, &mai, NULL, &vk->canvas_mem) == VK_SUCCESS &&
            vk->bind_img_mem(vk->device, vk->canvas_img, vk->canvas_mem, 0) == VK_SUCCESS) {
          VkImageViewCreateInfo cvci;
          memset(&cvci, 0, sizeof(cvci));
          cvci.sType = VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO;
          cvci.image = vk->canvas_img;
          cvci.viewType = VK_IMAGE_VIEW_TYPE_2D;
          cvci.format = vk->fmt;
          cvci.subresourceRange.aspectMask = VK_IMAGE_ASPECT_COLOR_BIT;
          cvci.subresourceRange.levelCount = 1;
          cvci.subresourceRange.layerCount = 1;
          if (vk->create_img_view(vk->device, &cvci, NULL, &vk->canvas_view) == VK_SUCCESS) {
            VkDescriptorImageInfo dii = {vk->sampler, vk->canvas_view,
                                         VK_IMAGE_LAYOUT_SHADER_READ_OPT};
            VkWriteDescriptorSet wds;
            memset(&wds, 0, sizeof(wds));
            wds.sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET;
            wds.dstSet = vk->desc_set;
            wds.dstBinding = 0;
            wds.descriptorCount = 1;
            wds.descriptorType = VK_DESCRIPTOR_TYPE_COMBINED_IMG_SMP;
            wds.pImageInfo = &dii;
            vk->update_desc_sets(vk->device, 1, &wds, 0, NULL);
          } else {
            ok = 0;
          }
        } else {
          ok = 0;
        }
      } else {
        ok = 0;
      }
    }
    if (!ok) {
      vk_destroy_canvas_and_fbs(vk);
      vk->has_pipeline = 0;
    }
  }

  if (vk->has_sdf_pipeline)
    if (vk->has_kawase && vk->width > 1 && vk->height > 1) {
      vk_ensure_blur_targets(vk, (vk->width + 1) / 2, (vk->height + 1) / 2);
    }
  return 1;
  return vk_ensure_staging(vk, (size_t)vk->width * (size_t)vk->height * 4u);
}
