/* Wayland EGL / GLES 3.0 instanced SDF renderer. */
static const char *SDF_VERT_SRC =
    "#version 300 es\n"
    "precision highp float;\n"
    "layout(location=0) in vec4 a_rect;\n"
    "layout(location=1) in vec4 a_c1;\n"
    "layout(location=2) in vec4 a_c2;\n"
    "layout(location=3) in vec4 a_bc;\n"
    "layout(location=4) in vec4 a_params;\n"
    "layout(location=5) in vec4 a_uv;\n"
    "layout(location=6) in vec4 a_clip;\n"
    "uniform vec2 u_res;\n"
    "out vec2 v_local;\n"
    "out vec2 v_size;\n"
    "out vec4 v_c1;\n"
    "out vec4 v_c2;\n"
    "out vec4 v_bc;\n"
    "out vec4 v_params;\n"
    "out vec2 v_uv;\n"
    "out vec2 v_atlas_uv;\n"
    "void main() {\n"
    "  vec2 p0 = a_rect.xy;\n"
    "  vec2 p1 = a_rect.xy + a_rect.zw;\n"
    "  vec2 c0 = max(p0, a_clip.xy);\n"
    "  vec2 c1 = min(p1, a_clip.zw);\n"
    "  if (c0.x >= c1.x || c0.y >= c1.y) {\n"
    "    gl_Position = vec4(2.0, 2.0, 0.0, 1.0);\n"
    "    return;\n"
    "  }\n"
    "  vec2 corner = vec2(float(gl_VertexID & 1), float((gl_VertexID >> 1) & 1));\n"
    "  vec2 pos = mix(c0, c1, corner);\n"
    "  vec2 ndc = (pos / u_res) * 2.0 - 1.0;\n"
    "  gl_Position = vec4(ndc.x, -ndc.y, 0.0, 1.0);\n"
    "  v_local = pos - p0;\n"
    "  v_size = a_rect.zw;\n"
    "  vec2 t = v_local / max(a_rect.zw, vec2(0.0001));\n"
    "  v_uv = t;\n"
    "  v_atlas_uv = mix(a_uv.xy, a_uv.zw, t);\n"
    "  v_c1 = a_c1; v_c2 = a_c2; v_bc = a_bc; v_params = a_params;\n"
    "}\n";

static const char *SDF_FRAG_SRC =
    "#version 300 es\n"
    "precision highp float;\n"
    "uniform sampler2D u_font;\n"
    "uniform sampler2D u_img;\n"
    "in vec2 v_local;\n"
    "in vec2 v_size;\n"
    "in vec4 v_c1;\n"
    "in vec4 v_c2;\n"
    "in vec4 v_bc;\n"
    "in vec4 v_params;\n"
    "in vec2 v_uv;\n"
    "in vec2 v_atlas_uv;\n"
    "out vec4 fragColor;\n"
    "float sdRoundedBox(vec2 p, vec2 b, float r) {\n"
    "  vec2 q = abs(p) - b + vec2(r);\n"
    "  return length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - r;\n"
    "}\n"
    "void main() {\n"
    "  if (v_params.z > 5.5) {\n"
    "    vec2 halfSize = v_size * 0.5;\n"
    "    float r = min(v_params.x, min(halfSize.x, halfSize.y));\n"
    "    float d = sdRoundedBox(v_local - halfSize, halfSize, r);\n"
    "    float aa = 1.0 - smoothstep(-0.5, 0.5, d);\n"
    "    float diag = clamp(1.0 - (v_uv.x * 0.35 + v_uv.y * 0.85), 0.0, 1.0);\n"
    "    float sheen = pow(diag, 2.2) * 0.24;\n"
    "    float topRim = exp(-max(v_local.y, 0.0) * 0.12) * 0.18;\n"
    "    float grain = (fract(sin(dot(floor(gl_FragCoord.xy), vec2(12.9898, 78.233))) * "
    "43758.5453) - 0.5) * 0.032;\n"
    "    vec3 baseRgb = v_c1.rgb + v_c2.rgb * (sheen + topRim) + vec3(grain);\n"
    "    vec4 col = vec4(clamp(baseRgb, 0.0, 1.0), v_c1.a);\n"
    "    float bw = v_params.y;\n"
    "    if (bw > 0.0) {\n"
    "      float bmix = smoothstep(-bw - 0.5, -bw + 0.5, d);\n"
    "      float rimBoost = mix(1.35, 0.72, clamp(v_uv.y, 0.0, 1.0));\n"
    "      vec4 rimCol = vec4(clamp(v_bc.rgb * rimBoost, 0.0, 1.0), v_bc.a);\n"
    "      col = mix(col, rimCol, bmix);\n"
    "    }\n"
    "    fragColor = vec4(col.rgb, col.a * aa);\n"
    "    return;\n"
    "  }\n"
    "  if (v_params.z > 4.5) {\n"
    "    vec2 p = v_local - v_size * 0.5;\n"
    "    float r = min(v_params.x, min(v_c2.x, v_c2.y));\n"
    "    float d = sdRoundedBox(p, v_c2.xy, r);\n"
    "    float blur = max(v_c2.z, 1.0);\n"
    "    float a = 1.0 - smoothstep(-blur * 0.35, blur * 1.45, d);\n"
    "    a = a * a;\n"
    "    fragColor = vec4(v_c1.rgb, v_c1.a * a);\n"
    "    return;\n"
    "  }\n"
    "  if (v_params.z > 3.5) {\n"
    "    float sd = texture(u_font, v_atlas_uv).r;\n"
    "    float fw = clamp(fwidth(sd), 0.015, 0.25);\n"
    "    float aa = smoothstep(0.5 - fw, 0.5 + fw, sd);\n"
    "    fragColor = vec4(v_c1.rgb, v_c1.a * aa);\n"
    "    return;\n"
    "  }\n"
    "  if (v_params.z > 2.5) {\n"
    "    vec2 a = v_c2.xy;\n"
    "    vec2 b = v_c2.zw;\n"
    "    vec2 pa = v_local - a;\n"
    "    vec2 ba = b - a;\n"
    "    float h = clamp(dot(pa, ba) / max(dot(ba, ba), 0.0001), 0.0, 1.0);\n"
    "    float d = length(pa - ba * h) - v_params.y;\n"
    "    float aa = 1.0 - smoothstep(-0.65, 0.65, d);\n"
    "    fragColor = vec4(v_c1.rgb, v_c1.a * aa);\n"
    "    return;\n"
    "  }\n"
    "  if (v_params.z > 1.5 && v_params.z < 2.5) {\n"
    "    vec2 halfSize = v_size * 0.5;\n"
    "    float r = min(v_params.x, min(halfSize.x, halfSize.y));\n"
    "    float d = sdRoundedBox(v_local - halfSize, halfSize, r);\n"
    "    float aa = 1.0 - smoothstep(-0.5, 0.5, d);\n"
    "    vec4 tex = texture(u_img, v_atlas_uv) * v_c1;\n"
    "    fragColor = vec4(tex.rgb, tex.a * aa);\n"
    "    return;\n"
    "  }\n"
    "  if (v_params.z > 0.5 && v_params.z < 1.5) {\n"
    "    float mask = texture(u_font, v_atlas_uv).r;\n"
    "    float lum = dot(v_c1.rgb, vec3(0.2126, 0.7152, 0.0722));\n"
    "    float alpha = pow(mask, mix(0.86, 1.12, lum));\n"
    "    fragColor = vec4(v_c1.rgb, v_c1.a * alpha);\n"
    "    return;\n"
    "  }\n"
    "  vec2 halfSize = v_size * 0.5;\n"
    "  float r = min(v_params.x, min(halfSize.x, halfSize.y));\n"
    "  float d = sdRoundedBox(v_local - halfSize, halfSize, r);\n"
    "  float aa = 1.0 - smoothstep(-0.5, 0.5, d);\n"
    "  vec4 fill = mix(v_c1, v_c2, clamp(v_uv.y, 0.0, 1.0));\n"
    "  float bw = v_params.y;\n"
    "  vec4 col = fill;\n"
    "  if (bw > 0.0) {\n"
    "    float bmix = smoothstep(-bw - 0.5, -bw + 0.5, d);\n"
    "    col = mix(fill, v_bc, bmix);\n"
    "  }\n"
    "  fragColor = vec4(col.rgb, col.a * aa);\n"
    "}\n";

static int init_wayland_egl(WaylandBackend *w, char *err, int err_len) {
  ui_font_init();
  w->wl_egl_lib = dlopen("libwayland-egl.so.1", RTLD_LAZY | RTLD_LOCAL);
  w->egl_lib = dlopen("libEGL.so.1", RTLD_LAZY | RTLD_LOCAL);
  w->gles_lib = dlopen("libGLESv2.so.2", RTLD_LAZY | RTLD_LOCAL);
  if (!w->wl_egl_lib || !w->egl_lib || !w->gles_lib) {
    snprintf(err, (size_t)err_len, "missing libwayland-egl.so.1 / libEGL.so.1 / libGLESv2.so.2");
    return -1;
  }

  w->p_wl_egl_window_create = dlsym(w->wl_egl_lib, "wl_egl_window_create");
  w->p_wl_egl_window_resize = dlsym(w->wl_egl_lib, "wl_egl_window_resize");
  w->p_wl_egl_window_destroy = dlsym(w->wl_egl_lib, "wl_egl_window_destroy");

  EGLDisplay (*p_eglGetDisplay)(void *) = dlsym(w->egl_lib, "eglGetDisplay");
  EGLBoolean (*p_eglInitialize)(EGLDisplay, EGLint *, EGLint *) =
      dlsym(w->egl_lib, "eglInitialize");
  EGLBoolean (*p_eglBindAPI)(EGLenum) = dlsym(w->egl_lib, "eglBindAPI");
  EGLBoolean (*p_eglChooseConfig)(EGLDisplay, const EGLint *, EGLConfig *, EGLint, EGLint *) =
      dlsym(w->egl_lib, "eglChooseConfig");
  EGLContext (*p_eglCreateContext)(EGLDisplay, EGLConfig, EGLContext, const EGLint *) =
      dlsym(w->egl_lib, "eglCreateContext");
  EGLSurface (*p_eglCreateWindowSurface)(EGLDisplay, EGLConfig, void *, const EGLint *) =
      dlsym(w->egl_lib, "eglCreateWindowSurface");
  w->p_eglMakeCurrent = dlsym(w->egl_lib, "eglMakeCurrent");
  w->p_eglSwapBuffers = dlsym(w->egl_lib, "eglSwapBuffers");
  w->p_eglSwapInterval = dlsym(w->egl_lib, "eglSwapInterval");
  w->p_eglDestroySurface = dlsym(w->egl_lib, "eglDestroySurface");
  w->p_eglDestroyContext = dlsym(w->egl_lib, "eglDestroyContext");
  w->p_eglTerminate = dlsym(w->egl_lib, "eglTerminate");
  w->p_eglQuerySurface = dlsym(w->egl_lib, "eglQuerySurface");
  const char *(*p_eglQueryString)(EGLDisplay, EGLint) = dlsym(w->egl_lib, "eglQueryString");
  void *(*p_eglGetProcAddress)(const char *) = dlsym(w->egl_lib, "eglGetProcAddress");

  if (!p_eglGetDisplay || !p_eglInitialize || !w->p_wl_egl_window_create) {
    snprintf(err, (size_t)err_len, "failed to resolve EGL symbols");
    return -1;
  }

  w->egl_dpy = p_eglGetDisplay(w->display);
  if (!w->egl_dpy || !p_eglInitialize(w->egl_dpy, NULL, NULL)) {
    snprintf(err, (size_t)err_len, "eglInitialize failed");
    return -1;
  }
  p_eglBindAPI(EGL_OPENGL_ES_API);

  const EGLint cfg_attr[] = {EGL_SURFACE_TYPE,
                             EGL_WINDOW_BIT,
                             EGL_RED_SIZE,
                             8,
                             EGL_GREEN_SIZE,
                             8,
                             EGL_BLUE_SIZE,
                             8,
                             EGL_ALPHA_SIZE,
                             0,
                             EGL_DEPTH_SIZE,
                             0,
                             EGL_STENCIL_SIZE,
                             0,
                             EGL_RENDERABLE_TYPE,
                             EGL_OPENGL_ES3_BIT,
                             EGL_NONE};
  EGLConfig cfg = NULL;
  EGLint num_cfg = 0;
  if (!p_eglChooseConfig(w->egl_dpy, cfg_attr, &cfg, 1, &num_cfg) || num_cfg < 1) {
    snprintf(err, (size_t)err_len, "eglChooseConfig (GLES 3.0) failed");
    return -1;
  }

  const EGLint ctx_attr[] = {EGL_CONTEXT_MAJOR_VERSION, 3, EGL_CONTEXT_MINOR_VERSION, 0, EGL_NONE};
  w->egl_ctx = p_eglCreateContext(w->egl_dpy, cfg, NULL, ctx_attr);
  w->wl_egl_win = w->p_wl_egl_window_create(w->surface, w->phys_w, w->phys_h);
  w->egl_surf = p_eglCreateWindowSurface(w->egl_dpy, cfg, w->wl_egl_win, NULL);
  if (!w->egl_ctx || !w->egl_surf ||
      !w->p_eglMakeCurrent(w->egl_dpy, w->egl_surf, w->egl_surf, w->egl_ctx)) {
    snprintf(err, (size_t)err_len, "eglMakeCurrent failed");
    return -1;
  }
  if (w->p_eglSwapInterval)
    w->p_eglSwapInterval(w->egl_dpy, 0);
  if (p_eglQueryString) {
    const char *exts = p_eglQueryString(w->egl_dpy, EGL_EXTENSIONS);
    if (exts && strstr(exts, "EGL_EXT_buffer_age") != NULL) {
      w->has_buffer_age = 1;
    }
    if (exts && p_eglGetProcAddress) {
      if (strstr(exts, "EGL_KHR_swap_buffers_with_damage") != NULL) {
        w->p_eglSwapBuffersWithDamage = p_eglGetProcAddress("eglSwapBuffersWithDamageKHR");
      } else if (strstr(exts, "EGL_EXT_swap_buffers_with_damage") != NULL) {
        w->p_eglSwapBuffersWithDamage = p_eglGetProcAddress("eglSwapBuffersWithDamageEXT");
      }
    }
  }
  w->egl_force_full = 1;
  update_surface_viewport(w);

  GLuint (*p_glCreateShader)(GLenum) = dlsym(w->gles_lib, "glCreateShader");
  void (*p_glShaderSource)(GLuint, GLsizei, const char **, const GLint *) =
      dlsym(w->gles_lib, "glShaderSource");
  void (*p_glCompileShader)(GLuint) = dlsym(w->gles_lib, "glCompileShader");
  void (*p_glGetShaderiv)(GLuint, GLenum, GLint *) = dlsym(w->gles_lib, "glGetShaderiv");
  GLuint (*p_glCreateProgram)(void) = dlsym(w->gles_lib, "glCreateProgram");
  void (*p_glAttachShader)(GLuint, GLuint) = dlsym(w->gles_lib, "glAttachShader");
  void (*p_glLinkProgram)(GLuint) = dlsym(w->gles_lib, "glLinkProgram");
  void (*p_glGetProgramiv)(GLuint, GLenum, GLint *) = dlsym(w->gles_lib, "glGetProgramiv");
  void (*p_glDeleteShader)(GLuint) = dlsym(w->gles_lib, "glDeleteShader");
  GLint (*p_glGetUniformLocation)(GLuint, const char *) =
      dlsym(w->gles_lib, "glGetUniformLocation");
  void (*p_glGenVertexArrays)(GLsizei, GLuint *) = dlsym(w->gles_lib, "glGenVertexArrays");
  void (*p_glGenBuffers)(GLsizei, GLuint *) = dlsym(w->gles_lib, "glGenBuffers");
  void (*p_glEnableVertexAttribArray)(GLuint) = dlsym(w->gles_lib, "glEnableVertexAttribArray");
  void (*p_glVertexAttribPointer)(GLuint, GLint, GLenum, GLboolean, GLsizei, const void *) =
      dlsym(w->gles_lib, "glVertexAttribPointer");
  void (*p_glVertexAttribDivisor)(GLuint, GLuint) = dlsym(w->gles_lib, "glVertexAttribDivisor");
  void (*p_glEnable)(GLenum) = dlsym(w->gles_lib, "glEnable");
  void (*p_glBlendFuncSeparate)(GLenum, GLenum, GLenum, GLenum) =
      dlsym(w->gles_lib, "glBlendFuncSeparate");
  void (*p_glGenTextures)(GLsizei, GLuint *) = dlsym(w->gles_lib, "glGenTextures");
  void (*p_glTexParameteri)(GLenum, GLenum, GLint) = dlsym(w->gles_lib, "glTexParameteri");
  const uint8_t *(*p_glGetString)(GLenum) = dlsym(w->gles_lib, "glGetString");

  w->p_glViewport = dlsym(w->gles_lib, "glViewport");
  w->p_glClearColor = dlsym(w->gles_lib, "glClearColor");
  w->p_glClear = dlsym(w->gles_lib, "glClear");
  w->p_glUseProgram = dlsym(w->gles_lib, "glUseProgram");
  w->p_glUniform2f = dlsym(w->gles_lib, "glUniform2f");
  w->p_glUniform1i = dlsym(w->gles_lib, "glUniform1i");
  w->p_glBindVertexArray = dlsym(w->gles_lib, "glBindVertexArray");
  w->p_glBindBuffer = dlsym(w->gles_lib, "glBindBuffer");
  w->p_glBufferData = dlsym(w->gles_lib, "glBufferData");
  w->p_glDrawArraysInstanced = dlsym(w->gles_lib, "glDrawArraysInstanced");
  w->p_glActiveTexture = dlsym(w->gles_lib, "glActiveTexture");
  w->p_glBindTexture = dlsym(w->gles_lib, "glBindTexture");
  w->p_glPixelStorei = dlsym(w->gles_lib, "glPixelStorei");
  w->p_glTexImage2D = dlsym(w->gles_lib, "glTexImage2D");
  w->p_glTexSubImage2D = dlsym(w->gles_lib, "glTexSubImage2D");
  w->p_glMapBufferRange = dlsym(w->gles_lib, "glMapBufferRange");
  w->p_glUnmapBuffer = dlsym(w->gles_lib, "glUnmapBuffer");
  w->p_glFenceSync = dlsym(w->gles_lib, "glFenceSync");
  w->p_glClientWaitSync = dlsym(w->gles_lib, "glClientWaitSync");
  w->p_glDeleteSync = dlsym(w->gles_lib, "glDeleteSync");
  w->p_glEnable = p_glEnable;
  w->p_glDisable = dlsym(w->gles_lib, "glDisable");
  w->p_glScissor = dlsym(w->gles_lib, "glScissor");
  w->p_glGenTextures = p_glGenTextures;
  w->p_glTexParameteri = p_glTexParameteri;
  w->p_glDeleteTextures = dlsym(w->gles_lib, "glDeleteTextures");
  w->p_glVertexAttribPointer = p_glVertexAttribPointer;

  GLuint vs = p_glCreateShader(GL_VERTEX_SHADER);
  p_glShaderSource(vs, 1, &SDF_VERT_SRC, NULL);
  p_glCompileShader(vs);
  GLint ok = 0;
  p_glGetShaderiv(vs, GL_COMPILE_STATUS, &ok);
  if (!ok) {
    snprintf(err, (size_t)err_len, "SDF vertex shader compile failed");
    return -1;
  }

  GLuint fs = p_glCreateShader(GL_FRAGMENT_SHADER);
  p_glShaderSource(fs, 1, &SDF_FRAG_SRC, NULL);
  p_glCompileShader(fs);
  p_glGetShaderiv(fs, GL_COMPILE_STATUS, &ok);
  if (!ok) {
    snprintf(err, (size_t)err_len, "SDF fragment shader compile failed");
    return -1;
  }

  w->prog = p_glCreateProgram();
  p_glAttachShader(w->prog, vs);
  p_glAttachShader(w->prog, fs);
  p_glLinkProgram(w->prog);
  p_glDeleteShader(vs);
  p_glDeleteShader(fs);
  p_glGetProgramiv(w->prog, GL_LINK_STATUS, &ok);
  if (!ok) {
    snprintf(err, (size_t)err_len, "SDF shader link failed");
    return -1;
  }

  w->u_res = p_glGetUniformLocation(w->prog, "u_res");
  w->u_font = p_glGetUniformLocation(w->prog, "u_font");
  w->u_img = p_glGetUniformLocation(w->prog, "u_img");

  p_glGenVertexArrays(3, w->vao);
  p_glGenBuffers(3, w->vbo);
  GLsizei stride = (GLsizei)sizeof(GpuInstance);
  for (int slot = 0; slot < 3; slot++) {
    w->vbo_cap[slot] = 0;
    w->vbo_fence[slot] = NULL;
    w->p_glBindVertexArray(w->vao[slot]);
    w->p_glBindBuffer(GL_ARRAY_BUFFER, w->vbo[slot]);
    for (GLuint loc = 0; loc < 7; loc++) {
      p_glEnableVertexAttribArray(loc);
      p_glVertexAttribPointer(loc, 4, GL_FLOAT, 0, stride, (const void *)(uintptr_t)(loc * 16));
      p_glVertexAttribDivisor(loc, 1);
    }
  }

  p_glGenTextures(1, &w->font_tex);
  w->p_glActiveTexture(GL_TEXTURE0);
  w->p_glBindTexture(GL_TEXTURE_2D, w->font_tex);
  w->p_glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
  p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
  p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);

  if (font_engine_is_active()) {
    int aw = 0, ah = 0;
    const uint8_t *pixels = font_atlas_pixels(&aw, &ah);
    p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
    p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
    w->p_glTexImage2D(GL_TEXTURE_2D, 0, GL_R8, aw, ah, 0, GL_RED, GL_UNSIGNED_BYTE, pixels);
    w->uploaded_atlas_ver = font_atlas_version();
    w->using_ft_atlas = 1;
  } else {
    uint8_t atlas[95 * 8 * 8];
    for (int g = 0; g < 95; g++) {
      for (int row = 0; row < 8; row++) {
        uint8_t bits = FONT8X8_ASCII[g][row];
        for (int col = 0; col < 8; col++) {
          atlas[row * (95 * 8) + g * 8 + col] = (bits & (0x80u >> col)) ? 255 : 0;
        }
      }
    }
    p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_NEAREST);
    p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_NEAREST);
    w->p_glTexImage2D(GL_TEXTURE_2D, 0, GL_R8, 95 * 8, 8, 0, GL_RED, GL_UNSIGNED_BYTE, atlas);
    w->using_ft_atlas = 0;
  }

  p_glEnable(GL_BLEND);
  p_glBlendFuncSeparate(GL_SRC_ALPHA, GL_ONE_MINUS_SRC_ALPHA, 1, GL_ONE_MINUS_SRC_ALPHA);

  const char *rend = p_glGetString ? (const char *)p_glGetString(GL_RENDERER) : "GLES3";
  snprintf(w->detail, sizeof(w->detail), "Wayland EGL/GLES3 SDF [%s%s] (%s)",
           w->vsync ? "vsync" : "nosync", w->has_buffer_age ? "+damage" : "", rend ? rend : "GPU");
  return 0;
}

static void wayland_render_egl(WaylandBackend *w, const DrawCmd *cmds, int cmd_count,
                               const uint8_t *text_buf, int text_len, UIFrameStats *out_stats) {

  /* EGL/GLES 3.0 instanced SDF frame render */
  double t0 = wl_now_ms();
  int count = 0;
  FClip cstack[16];
  int ctop = 0;
  cstack[0] = (FClip){0.0f, 0.0f, (float)w->phys_w, (float)w->phys_h};
  float inv_aw = 1.0f / (float)FONT_ATLAS_W;
  float inv_ah = 1.0f / (float)FONT_ATLAS_H;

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
      ensure_inst_cap(w, count + 1);
      GpuInstance *g = &w->inst_buf[count++];
      g->x = c->x;
      g->y = c->y;
      g->w = c->w;
      g->h = c->h;
      ui_argb_to_vec4(c->color, g->c1);
      ui_argb_to_vec4(c->color2 ? c->color2 : c->color, g->c2);
      ui_argb_to_vec4(c->border_color, g->bc);
      g->radius = c->radius;
      g->border_w = c->border_w;
      g->is_text = 0.0f;
      g->pad0 = 0.0f;
      g->u0 = g->v0 = g->u1 = g->v1 = 0.0f;
      g->cx0 = cl.x0;
      g->cy0 = cl.y0;
      g->cx1 = cl.x1;
      g->cy1 = cl.y1;
    } else if (c->kind == UI_CMD_TEXT_SDF) {
      int off = (int)c->color2;
      int len = (int)c->border_color;
      if (off < 0 || len <= 0 || off + len > text_len)
        continue;
      if (w->using_ft_atlas) {
        int fid = (int)roundf(c->h);
        float target_px = c->w > 6.0f ? c->w : 16.0f;
        const ShapedRun *run = font_shape_text_sdf(text_buf + off, len, fid);
        if (!run || run->count <= 0)
          continue;
        ensure_inst_cap(w, count + run->count);
        float sc = target_px / (float)FONT_SDF_REF_PX;
        float pen_x = c->x;
        float base_y = c->y + run->ascent * sc;
        float col4[4];
        ui_argb_to_vec4(c->color, col4);
        for (int gi = 0; gi < run->count; gi++) {
          const ShapedGlyph *sg = &run->glyphs[gi];
          if (sg->g.bw > 0 && sg->g.bh > 0) {
            GpuInstance *g = &w->inst_buf[count++];
            g->x = pen_x + (float)(sg->x_off + sg->g.left) * sc;
            g->y = base_y - (float)(sg->y_off + sg->g.top) * sc;
            g->w = (float)sg->g.bw * sc;
            g->h = (float)sg->g.bh * sc;
            memcpy(g->c1, col4, sizeof(col4));
            memset(g->c2, 0, sizeof(g->c2));
            memset(g->bc, 0, sizeof(g->bc));
            g->radius = 0.0f;
            g->border_w = 0.0f;
            g->is_text = 4.0f;
            g->pad0 = 0.0f;
            g->u0 = (float)sg->g.ax * inv_aw;
            g->v0 = (float)sg->g.ay * inv_ah;
            g->u1 = (float)(sg->g.ax + sg->g.bw) * inv_aw;
            g->v1 = (float)(sg->g.ay + sg->g.bh) * inv_ah;
            g->cx0 = cl.x0;
            g->cy0 = cl.y0;
            g->cx1 = cl.x1;
            g->cy1 = cl.y1;
          }
          pen_x += (float)sg->x_adv * sc;
        }
      }
    } else if (c->kind == UI_CMD_TEXT) {
      int off = (int)c->color2;
      int len = (int)c->border_color;
      if (off < 0 || len <= 0 || off + len > text_len)
        continue;

      if (w->using_ft_atlas) {
        int px = (int)roundf(c->w);
        int fid = (int)roundf(c->h);
        const ShapedRun *run = font_shape_text(text_buf + off, len, fid, px);
        if (!run || run->count <= 0)
          continue;
        ensure_inst_cap(w, count + run->count);
        float base_x = roundf(c->x);
        float base_y = roundf(c->y + run->ascent);
        float pen_x = base_x;
        float col4[4];
        ui_argb_to_vec4(c->color, col4);

        for (int gi = 0; gi < run->count; gi++) {
          const ShapedGlyph *sg = &run->glyphs[gi];
          if (sg->g.bw > 0 && sg->g.bh > 0) {
            GpuInstance *g = &w->inst_buf[count++];
            g->x = pen_x + (float)(sg->x_off + sg->g.left);
            g->y = base_y - (float)(sg->y_off + sg->g.top);
            g->w = (float)sg->g.bw;
            g->h = (float)sg->g.bh;
            memcpy(g->c1, col4, sizeof(col4));
            memset(g->c2, 0, sizeof(g->c2));
            memset(g->bc, 0, sizeof(g->bc));
            g->radius = 0.0f;
            g->border_w = 0.0f;
            g->is_text = 1.0f;
            g->pad0 = 0.0f;
            g->u0 = (float)sg->g.ax * inv_aw;
            g->v0 = (float)sg->g.ay * inv_ah;
            g->u1 = (float)(sg->g.ax + sg->g.bw) * inv_aw;
            g->v1 = (float)(sg->g.ay + sg->g.bh) * inv_ah;
            g->cx0 = cl.x0;
            g->cy0 = cl.y0;
            g->cx1 = cl.x1;
            g->cy1 = cl.y1;
          }
          pen_x += (float)sg->x_adv;
        }
      } else {
        int scale = (int)c->w / 8;
        if (scale < 1)
          scale = 1;
        float adv = (float)(8 * scale);
        ensure_inst_cap(w, count + len);
        for (int k = 0; k < len; k++) {
          uint8_t ch = text_buf[off + k];
          if (ch == ' ')
            continue;
          if (ch < 32 || ch > 126)
            ch = '?';
          int gi = ch - 32;
          GpuInstance *g = &w->inst_buf[count++];
          g->x = c->x + (float)k * adv;
          g->y = c->y;
          g->w = adv;
          g->h = adv;
          ui_argb_to_vec4(c->color, g->c1);
          memset(g->c2, 0, sizeof(g->c2));
          memset(g->bc, 0, sizeof(g->bc));
          g->radius = 0.0f;
          g->border_w = 0.0f;
          g->is_text = 1.0f;
          g->pad0 = 0.0f;
          g->u0 = (float)gi / 95.0f;
          g->v0 = 0.0f;
          g->u1 = (float)(gi + 1) / 95.0f;
          g->v1 = 1.0f;
          g->cx0 = cl.x0;
          g->cy0 = cl.y0;
          g->cx1 = cl.x1;
          g->cy1 = cl.y1;
        }
      }
    } else if (c->kind == UI_CMD_LINE) {
      float x0 = c->x, y0 = c->y, x1 = c->w, y1 = c->h;
      float half_w = (c->border_w > 0.25f ? c->border_w : 1.0f) * 0.5f;
      float pad = half_w + 1.5f;
      float bx0 = (x0 < x1 ? x0 : x1) - pad;
      float by0 = (y0 < y1 ? y0 : y1) - pad;
      float bx1 = (x0 > x1 ? x0 : x1) + pad;
      float by1 = (y0 > y1 ? y0 : y1) + pad;
      ensure_inst_cap(w, count + 1);
      GpuInstance *g = &w->inst_buf[count++];
      g->x = bx0;
      g->y = by0;
      g->w = bx1 - bx0;
      g->h = by1 - by0;
      ui_argb_to_vec4(c->color, g->c1);
      g->c2[0] = x0 - bx0;
      g->c2[1] = y0 - by0;
      g->c2[2] = x1 - bx0;
      g->c2[3] = y1 - by0;
      g->bc[0] = g->bc[1] = g->bc[2] = g->bc[3] = 0.0f;
      g->radius = 0.0f;
      g->border_w = half_w;
      g->is_text = 3.0f;
      g->pad0 = 0.0f;
      g->u0 = g->v0 = g->u1 = g->v1 = 0.0f;
      g->cx0 = cl.x0;
      g->cy0 = cl.y0;
      g->cx1 = cl.x1;
      g->cy1 = cl.y1;
    } else if (c->kind == UI_CMD_IMAGE) {
      uint32_t tid = c->color2;
      const UITexture *tex = ui_texture_get(tid);
      if (!tex)
        continue;
      ensure_inst_cap(w, count + 1);
      GpuInstance *g = &w->inst_buf[count++];
      g->x = c->x;
      g->y = c->y;
      g->w = c->w;
      g->h = c->h;
      uint32_t tint = c->color ? c->color : 0xFFFFFFFFu;
      ui_argb_to_vec4(tint, g->c1);
      memset(g->c2, 0, sizeof(g->c2));
      g->bc[0] = (float)(tex->version & 0xFFFFu);
      g->bc[1] = (float)((tex->version >> 16) & 0xFFFFu);
      g->bc[2] = (float)tex->w;
      g->bc[3] = (float)tex->h;
      g->radius = c->radius;
      g->border_w = 0.0f;
      g->is_text = 2.0f;
      g->pad0 = (float)tid;
      g->u0 = 0.0f;
      g->v0 = 0.0f;
      g->u1 = 1.0f;
      g->v1 = 1.0f;
      g->cx0 = cl.x0;
      g->cy0 = cl.y0;
      g->cx1 = cl.x1;
      g->cy1 = cl.y1;
    } else if (c->kind == UI_CMD_SHADOW) {
      float blur = c->border_w > 1.0f ? c->border_w : 1.0f;
      float pad = ceilf(blur * 1.65f);
      ensure_inst_cap(w, count + 1);
      GpuInstance *g = &w->inst_buf[count++];
      g->x = c->x - pad;
      g->y = c->y - pad;
      g->w = c->w + pad * 2.0f;
      g->h = c->h + pad * 2.0f;
      ui_argb_to_vec4(c->color, g->c1);
      g->c2[0] = c->w * 0.5f;
      g->c2[1] = c->h * 0.5f;
      g->c2[2] = blur;
      g->c2[3] = pad;
      memset(g->bc, 0, sizeof(g->bc));
      g->radius = c->radius;
      g->border_w = 0.0f;
      g->is_text = 5.0f;
      g->pad0 = 0.0f;
      g->u0 = g->v0 = g->u1 = g->v1 = 0.0f;
      g->cx0 = cl.x0;
      g->cy0 = cl.y0;
      g->cx1 = cl.x1;
      g->cy1 = cl.y1;
    } else if (c->kind == UI_CMD_GLASS) {
      ensure_inst_cap(w, count + 1);
      GpuInstance *g = &w->inst_buf[count++];
      g->x = c->x;
      g->y = c->y;
      g->w = c->w;
      g->h = c->h;
      ui_argb_to_vec4(c->color, g->c1);
      ui_argb_to_vec4(c->color2 ? c->color2 : 0x38FFFFFFu, g->c2);
      ui_argb_to_vec4(c->border_color, g->bc);
      g->radius = c->radius;
      g->border_w = c->border_w;
      g->is_text = 6.0f;
      g->pad0 = 0.0f;
      g->u0 = g->v0 = g->u1 = g->v1 = 0.0f;
      g->cx0 = cl.x0;
      g->cy0 = cl.y0;
      g->cx1 = cl.x1;
      g->cy1 = cl.y1;
    }
  }

  /* Compute dirty bounding box vs previous frame instances */
  int was_forced = w->egl_force_full;
  int dx0 = w->phys_w, dy0 = w->phys_h, dx1 = 0, dy1 = 0;
  int any_dirty = 0;
  if (was_forced || w->prev_inst_count == 0) {
    dx0 = 0;
    dy0 = 0;
    dx1 = w->phys_w;
    dy1 = w->phys_h;
    any_dirty = 1;
  } else {
    int nmin = count < w->prev_inst_count ? count : w->prev_inst_count;
    for (int i = 0; i < nmin; i++) {
      if (memcmp(&w->inst_buf[i], &w->prev_inst_buf[i], sizeof(GpuInstance)) != 0) {
        const GpuInstance *a = &w->inst_buf[i];
        const GpuInstance *b = &w->prev_inst_buf[i];
        const GpuInstance *pair[2] = {a, b};
        for (int p = 0; p < 2; p++) {
          float ix0 = pair[p]->x > pair[p]->cx0 ? pair[p]->x : pair[p]->cx0;
          float iy0 = pair[p]->y > pair[p]->cy0 ? pair[p]->y : pair[p]->cy0;
          float ix1 =
              (pair[p]->x + pair[p]->w) < pair[p]->cx1 ? (pair[p]->x + pair[p]->w) : pair[p]->cx1;
          float iy1 =
              (pair[p]->y + pair[p]->h) < pair[p]->cy1 ? (pair[p]->y + pair[p]->h) : pair[p]->cy1;
          if (ix1 > ix0 && iy1 > iy0) {
            int x0 = (int)floorf(ix0) - 2, y0 = (int)floorf(iy0) - 2;
            int x1 = (int)ceilf(ix1) + 2, y1 = (int)ceilf(iy1) + 2;
            if (x0 < dx0) {
              dx0 = x0;
            }
            if (y0 < dy0) {
              dy0 = y0;
            }
            if (x1 > dx1) {
              dx1 = x1;
            }
            if (y1 > dy1) {
              dy1 = y1;
            }
            any_dirty = 1;
          }
        }
      }
    }
    for (int i = nmin; i < count; i++) {
      const GpuInstance *a = &w->inst_buf[i];
      int x0 = (int)floorf(a->x) - 2, y0 = (int)floorf(a->y) - 2;
      int x1 = (int)ceilf(a->x + a->w) + 2, y1 = (int)ceilf(a->y + a->h) + 2;
      if (x0 < dx0) {
        dx0 = x0;
      }
      if (y0 < dy0) {
        dy0 = y0;
      }
      if (x1 > dx1) {
        dx1 = x1;
      }
      if (y1 > dy1) {
        dy1 = y1;
      }
      any_dirty = 1;
    }
    for (int i = nmin; i < w->prev_inst_count; i++) {
      const GpuInstance *b = &w->prev_inst_buf[i];
      int x0 = (int)floorf(b->x) - 2, y0 = (int)floorf(b->y) - 2;
      int x1 = (int)ceilf(b->x + b->w) + 2, y1 = (int)ceilf(b->y + b->h) + 2;
      if (x0 < dx0) {
        dx0 = x0;
      }
      if (y0 < dy0) {
        dy0 = y0;
      }
      if (x1 > dx1) {
        dx1 = x1;
      }
      if (y1 > dy1) {
        dy1 = y1;
      }
      any_dirty = 1;
    }
  }
  if (dx0 < 0) {
    dx0 = 0;
  }
  if (dy0 < 0) {
    dy0 = 0;
  }
  if (dx1 > w->phys_w) {
    dx1 = w->phys_w;
  }
  if (dy1 > w->phys_h) {
    dy1 = w->phys_h;
  }

  /* Snapshot current frame instances for next frame diff */
  if (count > w->prev_inst_cap) {
    int ncap = count < 512 ? 512 : count * 2;
    GpuInstance *nb = (GpuInstance *)realloc(w->prev_inst_buf, (size_t)ncap * sizeof(GpuInstance));
    if (nb) {
      w->prev_inst_buf = nb;
      w->prev_inst_cap = ncap;
    }
  }
  if (w->prev_inst_buf && count <= w->prev_inst_cap) {
    if (count > 0)
      memcpy(w->prev_inst_buf, w->inst_buf, (size_t)count * sizeof(GpuInstance));
    w->prev_inst_count = count;
  }

  /* Record dirty rect in 4-frame ring history and query EGL_BUFFER_AGE_EXT */
  int hslot = w->egl_dirty_head & 3;
  w->egl_dirty_hist[hslot].x0 = dx0;
  w->egl_dirty_hist[hslot].y0 = dy0;
  w->egl_dirty_hist[hslot].x1 = dx1;
  w->egl_dirty_hist[hslot].y1 = dy1;
  w->egl_dirty_hist[hslot].valid = any_dirty;
  w->egl_dirty_head++;

  /* EGL_BUFFER_AGE_EXT validated dirty-rect glScissor + instance culling:
     unions the last `age` dirty rects so Mesa triple-buffered backbuffers stay 100% artifact-free
     while slashing single-click/hover GPU work & VBO upload bandwidth. */
  int use_scissor = 0;
  int rx0 = 0, ry0 = 0, rx1 = w->phys_w, ry1 = w->phys_h;
  if (!w->egl_force_full && w->has_buffer_age && w->p_eglQuerySurface && w->p_glScissor) {
    EGLint age = 0;
    if (w->p_eglQuerySurface(w->egl_dpy, w->egl_surf, 0x313D /* EGL_BUFFER_AGE_EXT */, &age) &&
        age >= 1 && age <= 3 && w->egl_dirty_head >= age) {
      int ux0 = w->phys_w, uy0 = w->phys_h, ux1 = 0, uy1 = 0;
      int valid_all = 1;
      for (int k = 0; k < age; k++) {
        int idx = (w->egl_dirty_head - 1 - k) & 3;
        if (!w->egl_dirty_hist[idx].valid)
          continue;
        if (w->egl_dirty_hist[idx].x0 < ux0)
          ux0 = w->egl_dirty_hist[idx].x0;
        if (w->egl_dirty_hist[idx].y0 < uy0)
          uy0 = w->egl_dirty_hist[idx].y0;
        if (w->egl_dirty_hist[idx].x1 > ux1)
          ux1 = w->egl_dirty_hist[idx].x1;
        if (w->egl_dirty_hist[idx].y1 > uy1)
          uy1 = w->egl_dirty_hist[idx].y1;
      }
      if (valid_all) {
        if (ux1 <= ux0 || uy1 <= uy0) {
          /* No visual change; skip draw. */
          rx0 = ry0 = rx1 = ry1 = 0;
          use_scissor = 1;
        } else {
          ux0 -= 4;
          uy0 -= 4;
          ux1 += 4;
          uy1 += 4;
          if (ux0 < 0)
            ux0 = 0;
          if (uy0 < 0)
            uy0 = 0;
          if (ux1 > w->phys_w)
            ux1 = w->phys_w;
          if (uy1 > w->phys_h)
            uy1 = w->phys_h;
          /* Use scissor when dirty area is < 65% of framebuffer */
          if ((long long)(ux1 - ux0) * (long long)(uy1 - uy0) * 100LL <
              (long long)w->phys_w * (long long)w->phys_h * 65LL) {
            rx0 = ux0;
            ry0 = uy0;
            rx1 = ux1;
            ry1 = uy1;
            use_scissor = 1;
          }
        }
      }
    }
  }
  w->egl_force_full = 0;

  if (!was_forced && !any_dirty && use_scissor && rx1 <= rx0 && ry1 <= ry0 &&
      (!w->using_ft_atlas || w->uploaded_atlas_ver == font_atlas_version())) {
    memset(out_stats, 0, sizeof(*out_stats));
    out_stats->total_tiles = count;
    out_stats->render_ms = wl_now_ms() - t0;
    out_stats->present_ms = 0.0;
    return;
  }

  /* Select instances to upload & draw */
  const GpuInstance *upload_ptr = w->inst_buf;
  int draw_count = count;
  if (use_scissor) {
    if (rx1 <= rx0 || ry1 <= ry0) {
      draw_count = 0;
    } else {
      if (count > w->draw_inst_cap) {
        int ncap = count < 512 ? 512 : count * 2;
        GpuInstance *nb =
            (GpuInstance *)realloc(w->draw_inst_buf, (size_t)ncap * sizeof(GpuInstance));
        if (nb) {
          w->draw_inst_buf = nb;
          w->draw_inst_cap = ncap;
        }
      }
      if (w->draw_inst_buf && count <= w->draw_inst_cap) {
        int dc = 0;
        float frx0 = (float)rx0, fry0 = (float)ry0, frx1 = (float)rx1, fry1 = (float)ry1;
        for (int i = 0; i < count; i++) {
          const GpuInstance *g = &w->inst_buf[i];
          if (g->x + g->w + 2.0f >= frx0 && g->x - 2.0f <= frx1 && g->y + g->h + 2.0f >= fry0 &&
              g->y - 2.0f <= fry1 && g->cx1 >= frx0 && g->cx0 <= frx1 && g->cy1 >= fry0 &&
              g->cy0 <= fry1) {
            w->draw_inst_buf[dc++] = *g;
          }
        }
        upload_ptr = w->draw_inst_buf;
        draw_count = dc;
      }
    }
  }

  w->p_glViewport(0, 0, w->phys_w, w->phys_h);
  if (use_scissor && rx1 > rx0 && ry1 > ry0) {
    w->p_glEnable(GL_SCISSOR_TEST);
    w->p_glScissor(rx0, w->phys_h - ry1, rx1 - rx0, ry1 - ry0);
  }
  if (!use_scissor || (rx1 > rx0 && ry1 > ry0)) {
    w->p_glClearColor(0.06f, 0.07f, 0.10f, 1.0f);
    w->p_glClear(GL_COLOR_BUFFER_BIT);
  }
  w->p_glUseProgram(w->prog);
  w->p_glUniform2f(w->u_res, (float)w->phys_w, (float)w->phys_h);
  w->p_glUniform1i(w->u_font, 0);
  if (w->u_img >= 0)
    w->p_glUniform1i(w->u_img, 1);
  w->p_glActiveTexture(GL_TEXTURE0);
  w->p_glBindTexture(GL_TEXTURE_2D, w->font_tex);

  if (w->using_ft_atlas) {
    uint32_t ver = font_atlas_version();
    if (ver != w->uploaded_atlas_ver) {
      int aw = 0, ah = 0, ady0 = 0, ady1 = 0;
      const uint8_t *pixels = font_atlas_pixels(&aw, &ah);
      font_atlas_dirty_rows(&ady0, &ady1);
      if (ady1 > ady0 && ady1 <= ah && w->p_glTexSubImage2D) {
        w->p_glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
        w->p_glTexSubImage2D(GL_TEXTURE_2D, 0, 0, ady0, aw, ady1 - ady0, GL_RED, GL_UNSIGNED_BYTE,
                             pixels + (size_t)ady0 * (size_t)aw);
      }
      w->uploaded_atlas_ver = ver;
    }
  }

  int slot = w->vbo_slot;
  w->vbo_slot = (w->vbo_slot + 1) % 3;
  if (w->vbo_fence[slot] && w->p_glClientWaitSync && w->p_glDeleteSync) {
    w->p_glClientWaitSync(w->vbo_fence[slot], GL_SYNC_FLUSH_COMMANDS_BIT, 50000000ull);
    w->p_glDeleteSync(w->vbo_fence[slot]);
    w->vbo_fence[slot] = NULL;
  }

  w->p_glBindVertexArray(w->vao[slot]);
  w->p_glBindBuffer(GL_ARRAY_BUFFER, w->vbo[slot]);
  size_t bytes = (size_t)draw_count * sizeof(GpuInstance);
  if (bytes > w->vbo_cap[slot]) {
    size_t new_cap = bytes < 16384 ? 16384 : bytes * 2;
    w->p_glBufferData(GL_ARRAY_BUFFER, (GLsizeiptr)new_cap, NULL, GL_DYNAMIC_DRAW);
    w->vbo_cap[slot] = new_cap;
  }
  if (bytes > 0) {
    if (w->p_glMapBufferRange && w->p_glUnmapBuffer) {
      void *mapped = w->p_glMapBufferRange(GL_ARRAY_BUFFER, 0, (GLsizeiptr)bytes,
                                           GL_MAP_WRITE_BIT | GL_MAP_INVALIDATE_BUFFER_BIT |
                                               GL_MAP_UNSYNCHRONIZED_BIT);
      if (mapped) {
        memcpy(mapped, upload_ptr, bytes);
        w->p_glUnmapBuffer(GL_ARRAY_BUFFER);
      } else {
        w->p_glBufferData(GL_ARRAY_BUFFER, (GLsizeiptr)w->vbo_cap[slot], NULL, GL_DYNAMIC_DRAW);
        w->p_glBufferData(GL_ARRAY_BUFFER, (GLsizeiptr)bytes, upload_ptr, GL_DYNAMIC_DRAW);
      }
    } else {
      w->p_glBufferData(GL_ARRAY_BUFFER, (GLsizeiptr)bytes, upload_ptr, GL_DYNAMIC_DRAW);
    }
    int has_img = 0;
    for (int ii = 0; ii < draw_count; ii++) {
      float m = upload_ptr[ii].is_text;
      if (m > 1.5f && m < 2.5f) {
        has_img = 1;
        break;
      }
    }
    if (!has_img) {
      w->p_glDrawArraysInstanced(GL_TRIANGLE_STRIP, 0, 4, draw_count);
    } else {
      GLsizei stride = (GLsizei)sizeof(GpuInstance);
      int idx = 0;
      while (idx < draw_count) {
        float m0 = upload_ptr[idx].is_text;
        if (m0 > 1.5f && m0 < 2.5f) {
          uint32_t tid = (uint32_t)upload_ptr[idx].pad0;
          int end = idx + 1;
          while (end < draw_count && upload_ptr[end].is_text > 1.5f &&
                 upload_ptr[end].is_text < 2.5f && (uint32_t)upload_ptr[end].pad0 == tid)
            end++;
          const UITexture *tex = ui_texture_get(tid);
          if (tex && tid > 0 && tid < UI_MAX_TEXTURES) {
            w->p_glActiveTexture(GL_TEXTURE1);
            if (w->img_gl_tex[tid] == 0 && w->p_glGenTextures) {
              w->p_glGenTextures(1, &w->img_gl_tex[tid]);
            }
            w->p_glBindTexture(GL_TEXTURE_2D, w->img_gl_tex[tid]);
            if (w->img_gl_ver[tid] != tex->version) {
              w->p_glPixelStorei(GL_UNPACK_ALIGNMENT, 4);
              w->p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
              w->p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
              w->p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
              w->p_glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
              w->p_glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA8, tex->w, tex->h, 0, GL_RGBA,
                                GL_UNSIGNED_BYTE, tex->rgba);
              w->img_gl_ver[tid] = tex->version;
            }
            for (GLuint loc = 0; loc < 7; loc++) {
              w->p_glVertexAttribPointer(
                  loc, 4, GL_FLOAT, 0, stride,
                  (const void *)(uintptr_t)((size_t)idx * sizeof(GpuInstance) + loc * 16));
            }
            w->p_glDrawArraysInstanced(GL_TRIANGLE_STRIP, 0, 4, end - idx);
            w->p_glActiveTexture(GL_TEXTURE0);
          }
          idx = end;
        } else {
          int end = idx + 1;
          while (end < draw_count &&
                 !(upload_ptr[end].is_text > 1.5f && upload_ptr[end].is_text < 2.5f))
            end++;
          for (GLuint loc = 0; loc < 7; loc++) {
            w->p_glVertexAttribPointer(
                loc, 4, GL_FLOAT, 0, stride,
                (const void *)(uintptr_t)((size_t)idx * sizeof(GpuInstance) + loc * 16));
          }
          w->p_glDrawArraysInstanced(GL_TRIANGLE_STRIP, 0, 4, end - idx);
          idx = end;
        }
      }
      /* Restore attrib pointers to 0 */
      for (GLuint loc = 0; loc < 7; loc++) {
        w->p_glVertexAttribPointer(loc, 4, GL_FLOAT, 0, stride,
                                   (const void *)(uintptr_t)(loc * 16));
      }
    }
    if (w->p_glFenceSync) {
      w->vbo_fence[slot] = w->p_glFenceSync(GL_SYNC_GPU_COMMANDS_COMPLETE, 0);
    }
  }
  if (use_scissor && rx1 > rx0 && ry1 > ry0) {
    w->p_glDisable(GL_SCISSOR_TEST);
  }
  double t1 = wl_now_ms();

  request_frame_callback(w);
  if (w->p_eglSwapBuffersWithDamage && any_dirty && dx1 > dx0 && dy1 > dy0) {
    EGLint dmg[4] = {dx0, w->phys_h - dy1, dx1 - dx0, dy1 - dy0};
    w->p_eglSwapBuffersWithDamage(w->egl_dpy, w->egl_surf, dmg, 1);
  } else {
    w->p_eglSwapBuffers(w->egl_dpy, w->egl_surf);
  }
  if (w->display && w->wl_display_flush)
    w->wl_display_flush(w->display);
  double t2 = wl_now_ms();

  out_stats->dirty_tiles = draw_count;
  out_stats->total_tiles = count;
  out_stats->dirty_x = rx0;
  out_stats->dirty_y = ry0;
  out_stats->dirty_w = rx1 > rx0 ? (rx1 - rx0) : 0;
  out_stats->dirty_h = ry1 > ry0 ? (ry1 - ry0) : 0;
  out_stats->render_ms = t1 - t0;
  out_stats->present_ms = t2 - t1;
}
