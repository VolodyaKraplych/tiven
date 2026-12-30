/* Android ANativeWindow backend (GLES3 and CPU). */
#ifdef __ANDROID__
#include <EGL/egl.h>
#include <EGL/eglext.h>
#include <GLES3/gl3.h>
#include <android/log.h>
#include <android/native_window.h>
#include <math.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#if defined(__ARM_NEON) || defined(__aarch64__)
#include <arm_neon.h>
#endif
#include "../cpu/font_engine.h"
#include "../cpu/texture_cache.h"
#include "../common/ui_common.h"

#define AND_LOGI(...) __android_log_print(ANDROID_LOG_INFO, "UIEngine", __VA_ARGS__)
#define AND_LOGE(...) __android_log_print(ANDROID_LOG_ERROR, "UIEngine", __VA_ARGS__)

#define AND_MAX_GPU_INST 16384
#define AND_MAX_CLIP 16
#define AND_RING_VBOS 3

typedef EGLBoolean (*PFN_eglSwapBuffersWithDamageKHR)(EGLDisplay, EGLSurface, const EGLint *,
                                                      EGLint);

typedef struct {
  float rect[4];   /* x, y, w, h (physical px, top-left) */
  float c1[4];     /* RGBA 0..1 */
  float c2[4];     /* RGBA 0..1 (or line start/end xy for LINE) */
  float bc[4];     /* border RGBA 0..1 */
  float params[4]; /* radius, border_w, mode(0=rect,1=glyph,2=img,3=line,4=sdf_text), pad */
  float uv[4];     /* u0, v0, u1, v1 */
  float clip[4];   /* x0, y0, x1, y1 */
} AndroidGpuInst;

typedef struct {
  GLuint gl_tex;
  uint32_t version;
} AndroidGpuTex;

typedef struct AndroidBackend {
  ANativeWindow *window;
  CpuRenderer *cpu;

  /* EGL / GLES3 state */
  EGLDisplay dpy;
  EGLConfig cfg;
  EGLContext ctx;
  EGLSurface surf;
  EGLint native_visual_id;
  PFN_eglSwapBuffersWithDamageKHR swap_damage;
  int gpu_available;
  int use_gpu;
  int gpu_attached;
  int want_gpu;

  GLuint prog;
  GLint u_res;
  GLint u_font;
  GLint u_img;
  GLuint vao[AND_RING_VBOS];
  GLuint vbo[AND_RING_VBOS];
  int ring_idx;
  GLuint font_tex;
  uint32_t font_atlas_ver;
  AndroidGpuTex gpu_tex[UI_MAX_TEXTURES];
  AndroidGpuInst *inst_buf;
  int inst_count;

  int phys_w, phys_h;
  int width, height;
  float scale;
  int threads;

  /* Input & Insets */
  int touch_x, touch_y, touch_down, clicked, right_clicked, scroll_y;
  int should_close, resized;
  int key_pressed;
  char text_utf8[64];
  int text_len;
  int inset_top_px, inset_bottom_px, inset_ime_px;

  double last_render_ms;
  double last_present_ms;
  char detail[180];
} AndroidBackend;

static double android_now_ms(void) {
  struct timespec ts;
  clock_gettime(CLOCK_MONOTONIC, &ts);
  return (double)ts.tv_sec * 1000.0 + (double)ts.tv_nsec * 1e-6;
}

static inline void argb_to_vec4(uint32_t argb, float out[4]) {
  out[0] = (float)((argb >> 16) & 0xFF) * (1.0f / 255.0f);
  out[1] = (float)((argb >> 8) & 0xFF) * (1.0f / 255.0f);
  out[2] = (float)(argb & 0xFF) * (1.0f / 255.0f);
  out[3] = (float)((argb >> 24) & 0xFF) * (1.0f / 255.0f);
}

/* GLES 3.00 ES instanced SDF, R8 atlas, image, and line shader */
static const char *AND_SDF_VERT =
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
    "out highp vec2 v_local;\n"
    "out highp vec2 v_size;\n"
    "out mediump vec4 v_c1;\n"
    "out mediump vec4 v_c2;\n"
    "out mediump vec4 v_bc;\n"
    "out highp vec4 v_params;\n"
    "out highp vec2 v_uv;\n"
    "out highp vec2 v_atlas_uv;\n"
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

static const char *AND_SDF_FRAG =
    "#version 300 es\n"
    "precision mediump float;\n"
    "uniform sampler2D u_font;\n"
    "uniform sampler2D u_img;\n"
    "in highp vec2 v_local;\n"
    "in highp vec2 v_size;\n"
    "in mediump vec4 v_c1;\n"
    "in mediump vec4 v_c2;\n"
    "in mediump vec4 v_bc;\n"
    "in highp vec4 v_params;\n"
    "in highp vec2 v_uv;\n"
    "in highp vec2 v_atlas_uv;\n"
    "out mediump vec4 fragColor;\n"
    "highp float sdRoundedBox(highp vec2 p, highp vec2 b, highp float r) {\n"
    "  highp vec2 q = abs(p) - b + vec2(r);\n"
    "  return length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - r;\n"
    "}\n"
    "void main() {\n"
    "  if (v_params.z > 3.5) {\n"
    "    mediump float sd = texture(u_font, v_atlas_uv).r;\n"
    "    mediump float fw = clamp(fwidth(sd), 0.015, 0.25);\n"
    "    mediump float aa = smoothstep(0.5 - fw, 0.5 + fw, sd);\n"
    "    fragColor = vec4(v_c1.rgb, v_c1.a * aa);\n"
    "    return;\n"
    "  }\n"
    "  if (v_params.z > 2.5) {\n"
    "    highp vec2 a = v_c2.xy;\n"
    "    highp vec2 b = v_c2.zw;\n"
    "    highp vec2 pa = v_local - a;\n"
    "    highp vec2 ba = b - a;\n"
    "    highp float h = clamp(dot(pa, ba) / max(dot(ba, ba), 0.0001), 0.0, 1.0);\n"
    "    highp float d = length(pa - ba * h) - v_params.y;\n"
    "    mediump float aa = 1.0 - smoothstep(-0.65, 0.65, d);\n"
    "    fragColor = vec4(v_c1.rgb, v_c1.a * aa);\n"
    "    return;\n"
    "  }\n"
    "  if (v_params.z > 1.5) {\n"
    "    highp vec2 halfSize = v_size * 0.5;\n"
    "    highp float r = min(v_params.x, min(halfSize.x, halfSize.y));\n"
    "    highp float d = sdRoundedBox(v_local - halfSize, halfSize, r);\n"
    "    mediump float aa = 1.0 - smoothstep(-0.5, 0.5, d);\n"
    "    mediump vec4 tex = texture(u_img, v_atlas_uv) * v_c1;\n"
    "    fragColor = vec4(tex.rgb, tex.a * aa);\n"
    "    return;\n"
    "  }\n"
    "  if (v_params.z > 0.5) {\n"
    "    mediump float mask = texture(u_font, v_atlas_uv).r;\n"
    "    mediump float lum = dot(v_c1.rgb, vec3(0.2126, 0.7152, 0.0722));\n"
    "    mediump float alpha = pow(mask, mix(0.86, 1.12, lum));\n"
    "    fragColor = vec4(v_c1.rgb, v_c1.a * alpha);\n"
    "    return;\n"
    "  }\n"
    "  highp vec2 halfSize = v_size * 0.5;\n"
    "  highp float r = min(v_params.x, min(halfSize.x, halfSize.y));\n"
    "  highp float d = sdRoundedBox(v_local - halfSize, halfSize, r);\n"
    "  mediump float aa = 1.0 - smoothstep(-0.5, 0.5, d);\n"
    "  mediump vec4 fill = mix(v_c1, v_c2, clamp(v_uv.y, 0.0, 1.0));\n"
    "  highp float bw = v_params.y;\n"
    "  mediump vec4 col = fill;\n"
    "  if (bw > 0.0) {\n"
    "    mediump float bmix = smoothstep(-bw - 0.5, -bw + 0.5, d);\n"
    "    col = mix(fill, v_bc, bmix);\n"
    "  }\n"
    "  fragColor = vec4(col.rgb, col.a * aa);\n"
    "}\n";

static GLuint compile_shader(GLenum type, const char *src) {
  GLuint s = glCreateShader(type);
  glShaderSource(s, 1, &src, NULL);
  glCompileShader(s);
  GLint ok = 0;
  glGetShaderiv(s, GL_COMPILE_STATUS, &ok);
  if (!ok) {
    char log[256];
    glGetShaderInfoLog(s, sizeof(log), NULL, log);
    AND_LOGE("GLES3 shader compile error: %s", log);
    glDeleteShader(s);
    return 0;
  }
  return s;
}

static int android_gpu_init_gl_resources(AndroidBackend *a) {
  GLuint vs = compile_shader(GL_VERTEX_SHADER, AND_SDF_VERT);
  GLuint fs = compile_shader(GL_FRAGMENT_SHADER, AND_SDF_FRAG);
  if (!vs || !fs) {
    if (vs)
      glDeleteShader(vs);
    if (fs)
      glDeleteShader(fs);
    return 0;
  }
  a->prog = glCreateProgram();
  glAttachShader(a->prog, vs);
  glAttachShader(a->prog, fs);
  glLinkProgram(a->prog);
  glDeleteShader(vs);
  glDeleteShader(fs);
  GLint ok = 0;
  glGetProgramiv(a->prog, GL_LINK_STATUS, &ok);
  if (!ok) {
    AND_LOGE("GLES3 program link failed");
    glDeleteProgram(a->prog);
    a->prog = 0;
    return 0;
  }
  a->u_res = glGetUniformLocation(a->prog, "u_res");
  a->u_font = glGetUniformLocation(a->prog, "u_font");
  a->u_img = glGetUniformLocation(a->prog, "u_img");

  glGenVertexArrays(AND_RING_VBOS, a->vao);
  glGenBuffers(AND_RING_VBOS, a->vbo);
  GLsizei stride = (GLsizei)sizeof(AndroidGpuInst);
  for (int i = 0; i < AND_RING_VBOS; i++) {
    glBindVertexArray(a->vao[i]);
    glBindBuffer(GL_ARRAY_BUFFER, a->vbo[i]);
    glBufferData(GL_ARRAY_BUFFER, (GLsizeiptr)(AND_MAX_GPU_INST * sizeof(AndroidGpuInst)), NULL,
                 GL_STREAM_DRAW);
    const size_t offs[7] = {offsetof(AndroidGpuInst, rect),   offsetof(AndroidGpuInst, c1),
                            offsetof(AndroidGpuInst, c2),     offsetof(AndroidGpuInst, bc),
                            offsetof(AndroidGpuInst, params), offsetof(AndroidGpuInst, uv),
                            offsetof(AndroidGpuInst, clip)};
    for (GLuint loc = 0; loc < 7; loc++) {
      glEnableVertexAttribArray(loc);
      glVertexAttribPointer(loc, 4, GL_FLOAT, GL_FALSE, stride, (const void *)offs[loc]);
      glVertexAttribDivisor(loc, 1);
    }
  }
  glBindVertexArray(0);
  glBindBuffer(GL_ARRAY_BUFFER, 0);

  glGenTextures(1, &a->font_tex);
  glBindTexture(GL_TEXTURE_2D, a->font_tex);
  glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
  glTexStorage2D(GL_TEXTURE_2D, 1, GL_R8, FONT_ATLAS_W, FONT_ATLAS_H);
  a->font_atlas_ver = 0;

  if (!a->inst_buf) {
    a->inst_buf = (AndroidGpuInst *)malloc(AND_MAX_GPU_INST * sizeof(AndroidGpuInst));
  }
  return a->inst_buf != NULL;
}

static void android_gpu_detach_surface(AndroidBackend *a) {
  if (a->dpy != EGL_NO_DISPLAY) {
    eglMakeCurrent(a->dpy, EGL_NO_SURFACE, EGL_NO_SURFACE, EGL_NO_CONTEXT);
    if (a->surf != EGL_NO_SURFACE) {
      eglDestroySurface(a->dpy, a->surf);
      a->surf = EGL_NO_SURFACE;
    }
  }
  a->gpu_attached = 0;
}

static int android_gpu_attach_surface(AndroidBackend *a) {
  if (!a || !a->window)
    return 0;
  if (a->dpy == EGL_NO_DISPLAY) {
    a->dpy = eglGetDisplay(EGL_DEFAULT_DISPLAY);
    if (a->dpy == EGL_NO_DISPLAY)
      return 0;
    EGLint maj = 0, min = 0;
    if (!eglInitialize(a->dpy, &maj, &min)) {
      a->dpy = EGL_NO_DISPLAY;
      return 0;
    }
    const EGLint cfg_attr[] = {EGL_RENDERABLE_TYPE,
                               EGL_OPENGL_ES3_BIT,
                               EGL_SURFACE_TYPE,
                               EGL_WINDOW_BIT,
                               EGL_RED_SIZE,
                               8,
                               EGL_GREEN_SIZE,
                               8,
                               EGL_BLUE_SIZE,
                               8,
                               EGL_ALPHA_SIZE,
                               8,
                               EGL_DEPTH_SIZE,
                               0,
                               EGL_STENCIL_SIZE,
                               0,
                               EGL_NONE};
    EGLint n = 0;
    if (!eglChooseConfig(a->dpy, cfg_attr, &a->cfg, 1, &n) || n < 1) {
      eglTerminate(a->dpy);
      a->dpy = EGL_NO_DISPLAY;
      return 0;
    }
    eglGetConfigAttrib(a->dpy, a->cfg, EGL_NATIVE_VISUAL_ID, &a->native_visual_id);
    const EGLint ctx_attr[] = {EGL_CONTEXT_CLIENT_VERSION, 3, EGL_NONE};
    a->ctx = eglCreateContext(a->dpy, a->cfg, EGL_NO_CONTEXT, ctx_attr);
    if (a->ctx == EGL_NO_CONTEXT) {
      eglTerminate(a->dpy);
      a->dpy = EGL_NO_DISPLAY;
      return 0;
    }
    const char *ext = eglQueryString(a->dpy, EGL_EXTENSIONS);
    if (ext && strstr(ext, "EGL_KHR_swap_buffers_with_damage")) {
      a->swap_damage =
          (PFN_eglSwapBuffersWithDamageKHR)eglGetProcAddress("eglSwapBuffersWithDamageKHR");
    }
  }

  if (a->surf == EGL_NO_SURFACE) {
    ANativeWindow_setBuffersGeometry(a->window, 0, 0, a->native_visual_id);
    a->surf = eglCreateWindowSurface(a->dpy, a->cfg, a->window, NULL);
    if (a->surf == EGL_NO_SURFACE) {
      AND_LOGE("eglCreateWindowSurface failed: 0x%x", eglGetError());
      return 0;
    }
  }

  if (!eglMakeCurrent(a->dpy, a->surf, a->surf, a->ctx)) {
    android_gpu_detach_surface(a);
    return 0;
  }
  eglSwapInterval(a->dpy, 1);

  if (a->prog == 0) {
    if (!android_gpu_init_gl_resources(a)) {
      android_gpu_detach_surface(a);
      return 0;
    }
  }
  a->gpu_available = 1;
  a->gpu_attached = 1;
  return 1;
}

static void android_gpu_destroy_all(AndroidBackend *a) {
  if (a->dpy != EGL_NO_DISPLAY && a->ctx != EGL_NO_CONTEXT && a->surf != EGL_NO_SURFACE) {
    eglMakeCurrent(a->dpy, a->surf, a->surf, a->ctx);
    if (a->prog) {
      glDeleteProgram(a->prog);
      a->prog = 0;
    }
    if (a->font_tex) {
      glDeleteTextures(1, &a->font_tex);
      a->font_tex = 0;
    }
    for (int i = 0; i < UI_MAX_TEXTURES; i++) {
      if (a->gpu_tex[i].gl_tex) {
        glDeleteTextures(1, &a->gpu_tex[i].gl_tex);
        a->gpu_tex[i].gl_tex = 0;
        a->gpu_tex[i].version = 0;
      }
    }
    glDeleteVertexArrays(AND_RING_VBOS, a->vao);
    glDeleteBuffers(AND_RING_VBOS, a->vbo);
  }
  android_gpu_detach_surface(a);
  if (a->dpy != EGL_NO_DISPLAY) {
    if (a->ctx != EGL_NO_CONTEXT) {
      eglDestroyContext(a->dpy, a->ctx);
      a->ctx = EGL_NO_CONTEXT;
    }
    eglTerminate(a->dpy);
    a->dpy = EGL_NO_DISPLAY;
  }
  if (a->inst_buf) {
    free(a->inst_buf);
    a->inst_buf = NULL;
  }
}

static void android_update_detail(AndroidBackend *a) {
  if (a->use_gpu && a->gpu_attached) {
    const char *renderer = (const char *)glGetString(GL_RENDERER);
    snprintf(a->detail, sizeof(a->detail), "Android EGL/GLES3 SDF (%s, %.2fx DPI)",
             renderer ? renderer : "Mali/Adreno", a->scale);
  } else {
    snprintf(a->detail, sizeof(a->detail), "Android CPU NEON (64x32 tiles, %dT, %.2fx DPI)",
             a->threads, a->scale);
  }
}

static void android_gpu_flush(AndroidBackend *a, GLuint img_tex) {
  if (a->inst_count <= 0)
    return;
  int slot = a->ring_idx;
  glBindVertexArray(a->vao[slot]);
  glBindBuffer(GL_ARRAY_BUFFER, a->vbo[slot]);
  glBufferSubData(GL_ARRAY_BUFFER, 0, (GLsizeiptr)((size_t)a->inst_count * sizeof(AndroidGpuInst)),
                  a->inst_buf);
  if (img_tex) {
    glActiveTexture(GL_TEXTURE1);
    glBindTexture(GL_TEXTURE_2D, img_tex);
  }
  glDrawArraysInstanced(GL_TRIANGLE_STRIP, 0, 4, a->inst_count);
  a->inst_count = 0;
}

static GLuint android_gpu_ensure_tex(AndroidBackend *a, uint32_t tex_id) {
  if (tex_id == 0 || tex_id >= UI_MAX_TEXTURES)
    return 0;
  const UITexture *t = ui_texture_get(tex_id);
  if (!t || !t->rgba || t->w <= 0 || t->h <= 0)
    return 0;
  AndroidGpuTex *gt = &a->gpu_tex[tex_id];
  if (gt->gl_tex && gt->version == t->version)
    return gt->gl_tex;
  if (!gt->gl_tex)
    glGenTextures(1, &gt->gl_tex);
  glActiveTexture(GL_TEXTURE1);
  glBindTexture(GL_TEXTURE_2D, gt->gl_tex);
  glPixelStorei(GL_UNPACK_ALIGNMENT, 4);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MIN_FILTER, GL_LINEAR);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_MAG_FILTER, GL_LINEAR);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_S, GL_CLAMP_TO_EDGE);
  glTexParameteri(GL_TEXTURE_2D, GL_TEXTURE_WRAP_T, GL_CLAMP_TO_EDGE);
  glTexImage2D(GL_TEXTURE_2D, 0, GL_RGBA8, t->w, t->h, 0, GL_RGBA, GL_UNSIGNED_BYTE, t->rgba);
  gt->version = t->version;
  return gt->gl_tex;
}

static void android_gpu_sync_atlas(AndroidBackend *a) {
  uint32_t ver = font_atlas_version();
  if (ver == a->font_atlas_ver && a->font_atlas_ver != 0)
    return;
  int aw = 0, ah = 0;
  const uint8_t *px = font_atlas_pixels(&aw, &ah);
  if (!px || aw <= 0 || ah <= 0)
    return;
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, a->font_tex);
  glPixelStorei(GL_UNPACK_ALIGNMENT, 1);
  int y0 = 0, y1 = ah;
  if (a->font_atlas_ver != 0) {
    font_atlas_dirty_rows(&y0, &y1);
    if (y0 < 0)
      y0 = 0;
    if (y1 > ah)
      y1 = ah;
    if (y1 <= y0) {
      y0 = 0;
      y1 = ah;
    }
  }
  glTexSubImage2D(GL_TEXTURE_2D, 0, 0, y0, aw, y1 - y0, GL_RED, GL_UNSIGNED_BYTE,
                  px + (size_t)y0 * (size_t)aw);
  a->font_atlas_ver = ver;
}

static void android_gpu_render(AndroidBackend *a, const DrawCmd *cmds, int cmd_count,
                               const uint8_t *text_buf, int text_len, UIFrameStats *out_stats) {
  double t0 = android_now_ms();
  EGLint sw = 0, sh = 0;
  eglQuerySurface(a->dpy, a->surf, EGL_WIDTH, &sw);
  eglQuerySurface(a->dpy, a->surf, EGL_HEIGHT, &sh);
  if (sw > 0 && sh > 0 && (sw != a->phys_w || sh != a->phys_h)) {
    a->phys_w = sw;
    a->phys_h = sh;
    a->width = (int)roundf((float)sw / a->scale);
    a->height = (int)roundf((float)sh / a->scale);
    a->resized = 1;
  }

  glViewport(0, 0, a->phys_w, a->phys_h);
  glDisable(GL_DEPTH_TEST);
  glDisable(GL_CULL_FACE);
  glEnable(GL_BLEND);
  glBlendFuncSeparate(GL_SRC_ALPHA, GL_ONE_MINUS_SRC_ALPHA, GL_ONE, GL_ONE_MINUS_SRC_ALPHA);
  glClearColor(0.05f, 0.07f, 0.11f, 1.0f);
  glClear(GL_COLOR_BUFFER_BIT);

  glUseProgram(a->prog);
  glUniform2f(a->u_res, (float)a->phys_w, (float)a->phys_h);
  glUniform1i(a->u_font, 0);
  glUniform1i(a->u_img, 1);

  float clip_stack[AND_MAX_CLIP][4];
  int clip_top = 0;
  clip_stack[0][0] = 0.0f;
  clip_stack[0][1] = 0.0f;
  clip_stack[0][2] = (float)a->phys_w;
  clip_stack[0][3] = (float)a->phys_h;

  a->inst_count = 0;
  a->ring_idx = (a->ring_idx + 1) % AND_RING_VBOS;
  GLuint active_img = 0;

  for (int i = 0; i < cmd_count; i++) {
    const DrawCmd *c = &cmds[i];
    if (c->kind == UI_CMD_CLIP_PUSH) {
      if (clip_top + 1 < AND_MAX_CLIP) {
        const float *p = clip_stack[clip_top];
        float *n = clip_stack[++clip_top];
        n[0] = fmaxf(p[0], c->x);
        n[1] = fmaxf(p[1], c->y);
        n[2] = fminf(p[2], c->x + c->w);
        n[3] = fminf(p[3], c->y + c->h);
      }
      continue;
    }
    if (c->kind == UI_CMD_CLIP_POP) {
      if (clip_top > 0)
        clip_top--;
      continue;
    }
    if (c->kind == UI_CMD_SCROLL_BLIT)
      continue;

    const float *cl = clip_stack[clip_top];
    if (cl[0] >= cl[2] || cl[1] >= cl[3])
      continue;

    if (c->kind == UI_CMD_RECT) {
      if (a->inst_count >= AND_MAX_GPU_INST)
        android_gpu_flush(a, active_img);
      AndroidGpuInst *in = &a->inst_buf[a->inst_count++];
      in->rect[0] = c->x;
      in->rect[1] = c->y;
      in->rect[2] = c->w;
      in->rect[3] = c->h;
      argb_to_vec4(c->color, in->c1);
      argb_to_vec4(c->color2 ? c->color2 : c->color, in->c2);
      argb_to_vec4(c->border_color, in->bc);
      in->params[0] = c->radius;
      in->params[1] = c->border_w;
      in->params[2] = 0.0f;
      in->params[3] = 0.0f;
      in->uv[0] = in->uv[1] = 0.0f;
      in->uv[2] = in->uv[3] = 1.0f;
      memcpy(in->clip, cl, 16);
    } else if (c->kind == UI_CMD_LINE) {
      if (a->inst_count >= AND_MAX_GPU_INST)
        android_gpu_flush(a, active_img);
      float pad = c->border_w + 2.0f;
      float x0 = fminf(c->x, c->w) - pad;
      float y0 = fminf(c->y, c->h) - pad;
      float x1 = fmaxf(c->x, c->w) + pad;
      float y1 = fmaxf(c->y, c->h) + pad;
      AndroidGpuInst *in = &a->inst_buf[a->inst_count++];
      in->rect[0] = x0;
      in->rect[1] = y0;
      in->rect[2] = x1 - x0;
      in->rect[3] = y1 - y0;
      argb_to_vec4(c->color, in->c1);
      in->c2[0] = c->x - x0;
      in->c2[1] = c->y - y0;
      in->c2[2] = c->w - x0;
      in->c2[3] = c->h - y0;
      memset(in->bc, 0, 16);
      in->params[0] = 0.0f;
      in->params[1] = c->border_w * 0.5f;
      in->params[2] = 3.0f;
      in->params[3] = 0.0f;
      in->uv[0] = in->uv[1] = 0.0f;
      in->uv[2] = in->uv[3] = 1.0f;
      memcpy(in->clip, cl, 16);
    } else if (c->kind == UI_CMD_IMAGE) {
      GLuint tex = android_gpu_ensure_tex(a, c->color2);
      if (!tex)
        continue;
      if (active_img != tex || a->inst_count >= AND_MAX_GPU_INST) {
        android_gpu_flush(a, active_img);
        active_img = tex;
      }
      AndroidGpuInst *in = &a->inst_buf[a->inst_count++];
      in->rect[0] = c->x;
      in->rect[1] = c->y;
      in->rect[2] = c->w;
      in->rect[3] = c->h;
      argb_to_vec4(c->color ? c->color : 0xFFFFFFFFu, in->c1);
      memset(in->c2, 0, 16);
      memset(in->bc, 0, 16);
      in->params[0] = c->radius;
      in->params[1] = 0.0f;
      in->params[2] = 2.0f;
      in->params[3] = 0.0f;
      in->uv[0] = 0.0f;
      in->uv[1] = 0.0f;
      in->uv[2] = 1.0f;
      in->uv[3] = 1.0f;
      memcpy(in->clip, cl, 16);
    } else if (c->kind == UI_CMD_TEXT || c->kind == UI_CMD_TEXT_SDF) {
      int off = (int)c->color2;
      int len = (int)c->border_color;
      if (!text_buf || off < 0 || len <= 0 || off + len > text_len)
        continue;
      int font_id = (int)c->h;
      int px_size = (int)roundf(c->w);
      if (px_size < 6)
        px_size = 6;
      const ShapedRun *run = font_shape_text(text_buf + off, len, font_id, px_size);
      if (!run || run->count <= 0)
        continue;
      float inv_w = 1.0f / (float)FONT_ATLAS_W;
      float inv_h = 1.0f / (float)FONT_ATLAS_H;
      float pen_x = c->x;
      float base_y = c->y + run->ascent;
      float col[4];
      argb_to_vec4(c->color, col);
      for (int gi = 0; gi < run->count; gi++) {
        const ShapedGlyph *sg = &run->glyphs[gi];
        if (sg->g.bw > 0 && sg->g.bh > 0) {
          if (a->inst_count >= AND_MAX_GPU_INST) {
            android_gpu_sync_atlas(a);
            android_gpu_flush(a, active_img);
          }
          AndroidGpuInst *in = &a->inst_buf[a->inst_count++];
          in->rect[0] = floorf(pen_x + (float)sg->x_off + (float)sg->g.left + 0.5f);
          in->rect[1] = floorf(base_y - (float)sg->y_off - (float)sg->g.top + 0.5f);
          in->rect[2] = (float)sg->g.bw;
          in->rect[3] = (float)sg->g.bh;
          memcpy(in->c1, col, 16);
          memset(in->c2, 0, 16);
          memset(in->bc, 0, 16);
          in->params[0] = 0.0f;
          in->params[1] = 0.0f;
          in->params[2] = 1.0f;
          in->params[3] = 0.0f;
          in->uv[0] = (float)sg->g.ax * inv_w;
          in->uv[1] = (float)sg->g.ay * inv_h;
          in->uv[2] = (float)(sg->g.ax + sg->g.bw) * inv_w;
          in->uv[3] = (float)(sg->g.ay + sg->g.bh) * inv_h;
          memcpy(in->clip, cl, 16);
        }
        pen_x += (float)sg->x_adv;
      }
    }
  }

  android_gpu_sync_atlas(a);
  glActiveTexture(GL_TEXTURE0);
  glBindTexture(GL_TEXTURE_2D, a->font_tex);
  android_gpu_flush(a, active_img);

  double t1 = android_now_ms();
  EGLBoolean ok = eglSwapBuffers(a->dpy, a->surf);
  if (!ok) {
    EGLint err = eglGetError();
    AND_LOGE("eglSwapBuffers error 0x%x: falling back to CPU NEON", err);
    android_gpu_detach_surface(a);
    a->use_gpu = 0;
    a->want_gpu = 0;
    ANativeWindow_setBuffersGeometry(a->window, a->phys_w, a->phys_h, WINDOW_FORMAT_RGBA_8888);
    android_update_detail(a);
  }
  double t2 = android_now_ms();
  a->last_render_ms = t1 - t0;
  a->last_present_ms = t2 - t1;
  if (out_stats) {
    out_stats->render_ms = a->last_render_ms;
    out_stats->present_ms = a->last_present_ms;
  }
}

AndroidBackend *android_backend_attach(ANativeWindow *win, float density, int threads) {
  if (!win)
    return NULL;
  AndroidBackend *a = (AndroidBackend *)calloc(1, sizeof(AndroidBackend));
  if (!a)
    return NULL;
  a->window = win;
  a->dpy = EGL_NO_DISPLAY;
  a->ctx = EGL_NO_CONTEXT;
  a->surf = EGL_NO_SURFACE;
  a->scale = (density > 0.5f) ? density : 2.0f;
  a->threads = (threads > 0) ? threads : 4;
  a->phys_w = ANativeWindow_getWidth(win);
  a->phys_h = ANativeWindow_getHeight(win);
  if (a->phys_w <= 0)
    a->phys_w = 720;
  if (a->phys_h <= 0)
    a->phys_h = 1600;
  a->width = (int)roundf((float)a->phys_w / a->scale);
  a->height = (int)roundf((float)a->phys_h / a->scale);

  /* Keep CPU renderer initialized for fallback or runtime switching. */
  a->cpu = cpu_renderer_create(a->phys_w, a->phys_h, a->threads);

  /* Prefer EGL/GLES3 on attach; fall back to CPU if unavailable. */
  a->want_gpu = 1;
  if (android_gpu_attach_surface(a)) {
    a->use_gpu = 1;
    AND_LOGI("Android GPU backend active: EGL/GLES3 (%dx%d @ %.2fx)", a->phys_w, a->phys_h,
             a->scale);
  } else {
    a->use_gpu = 0;
    a->want_gpu = 0;
    ANativeWindow_setBuffersGeometry(win, a->phys_w, a->phys_h, WINDOW_FORMAT_RGBA_8888);
    AND_LOGI("Android CPU NEON fallback active (%dx%d @ %.2fx)", a->phys_w, a->phys_h, a->scale);
  }
  android_update_detail(a);
  return a;
}

int android_backend_set_gpu(AndroidBackend *a, int want_gpu) {
  if (!a || !a->window)
    return 0;
  want_gpu = want_gpu ? 1 : 0;
  if (want_gpu == a->use_gpu)
    return a->use_gpu;
  if (want_gpu) {
    if (android_gpu_attach_surface(a)) {
      a->use_gpu = 1;
      a->want_gpu = 1;
      android_update_detail(a);
      return 1;
    }
    /* Stay cleanly on CPU NEON if EGL reattach fails */
    ANativeWindow_setBuffersGeometry(a->window, a->phys_w, a->phys_h, WINDOW_FORMAT_RGBA_8888);
    a->use_gpu = 0;
    a->want_gpu = 0;
    android_update_detail(a);
    return 0;
  } else {
    /* Mandatory Android BufferQueue disconnect before ANativeWindow_lock */
    android_gpu_detach_surface(a);
    ANativeWindow_setBuffersGeometry(a->window, a->phys_w, a->phys_h, WINDOW_FORMAT_RGBA_8888);
    if (a->cpu)
      cpu_renderer_invalidate(a->cpu);
    a->use_gpu = 0;
    a->want_gpu = 0;
    android_update_detail(a);
    return 0;
  }
}

int android_backend_is_gpu(AndroidBackend *a) {
  return (a && a->use_gpu && a->gpu_attached) ? 1 : 0;
}

double android_backend_last_frame_ms(AndroidBackend *a) {
  return a ? (a->last_render_ms + a->last_present_ms) : 0.0;
}

/* Feed Android MotionEvent (action: 0=DOWN, 1=UP, 2=MOVE, 3=CANCEL, 8=SCROLL) */
void android_backend_touch(AndroidBackend *a, int action, float px, float py, int scroll_delta) {
  if (!a)
    return;
  a->touch_x = (int)roundf(px / a->scale);
  a->touch_y = (int)roundf(py / a->scale);
  if (action == 0) {
    a->touch_down = 1;
  } else if (action == 1) {
    if (a->touch_down)
      a->clicked = 1;
    a->touch_down = 0;
  } else if (action == 3) {
    a->touch_down = 0;
  } else if (action == 8) {
    a->scroll_y += scroll_delta;
  }
}

void android_backend_key(AndroidBackend *a, int key_code, uint32_t unicode_ch) {
  if (!a)
    return;
  if (key_code != 0)
    a->key_pressed = key_code;
  if (unicode_ch >= 32 && unicode_ch < 127 && a->text_len + 1 < (int)sizeof(a->text_utf8)) {
    a->text_utf8[a->text_len++] = (char)unicode_ch;
    a->text_utf8[a->text_len] = '\0';
  }
}

void android_backend_text_utf8(AndroidBackend *a, const char *utf8, int len) {
  if (!a || !utf8 || len <= 0)
    return;
  int avail = (int)sizeof(a->text_utf8) - 1 - a->text_len;
  if (avail <= 0)
    return;
  if (len > avail)
    len = avail;
  memcpy(a->text_utf8 + a->text_len, utf8, (size_t)len);
  a->text_len += len;
  a->text_utf8[a->text_len] = '\0';
}

void android_backend_set_insets(AndroidBackend *a, int top_px, int bottom_px, int ime_px) {
  if (!a)
    return;
  a->inset_top_px = top_px > 0 ? top_px : 0;
  a->inset_bottom_px = bottom_px > 0 ? bottom_px : 0;
  a->inset_ime_px = ime_px > 0 ? ime_px : 0;
}

void android_backend_get_insets_dp(AndroidBackend *a, float *top_dp, float *bottom_dp,
                                   float *ime_dp) {
  if (!a)
    return;
  float inv = (a->scale > 0.5f) ? (1.0f / a->scale) : 0.5f;
  if (top_dp)
    *top_dp = (float)a->inset_top_px * inv;
  if (bottom_dp)
    *bottom_dp = (float)a->inset_bottom_px * inv;
  if (ime_dp)
    *ime_dp = (float)a->inset_ime_px * inv;
}

void android_backend_poll(AndroidBackend *a, UIInputState *out) {
  if (!a || !out)
    return;
  int nw = ANativeWindow_getWidth(a->window);
  int nh = ANativeWindow_getHeight(a->window);
  if (nw > 0 && nh > 0 && (nw != a->phys_w || nh != a->phys_h)) {
    a->phys_w = nw;
    a->phys_h = nh;
    a->width = (int)roundf((float)nw / a->scale);
    a->height = (int)roundf((float)nh / a->scale);
    a->resized = 1;
    if (!a->use_gpu) {
      ANativeWindow_setBuffersGeometry(a->window, nw, nh, WINDOW_FORMAT_RGBA_8888);
    }
    if (a->cpu)
      cpu_renderer_resize(a->cpu, nw, nh);
  }
  out->mouse_x = a->touch_x;
  out->mouse_y = a->touch_y;
  out->mouse_down = a->touch_down;
  out->clicked = a->clicked;
  out->right_clicked = a->right_clicked;
  out->scroll_y = a->scroll_y;
  out->width = a->width;
  out->height = a->height;
  out->scale = a->scale;
  out->resized = a->resized;
  out->should_close = a->should_close;
  a->should_close = 0;
  out->key_pressed = a->key_pressed;
  int copy_len = a->text_len;
  if (copy_len > (int)sizeof(out->text_utf8) - 1)
    copy_len = (int)sizeof(out->text_utf8) - 1;
  out->text_len = copy_len;
  if (copy_len > 0) {
    memcpy(out->text_utf8, a->text_utf8, (size_t)copy_len);
    out->text_utf8[copy_len] = '\0';
  } else {
    out->text_utf8[0] = '\0';
  }
  a->clicked = a->right_clicked = a->scroll_y = a->resized = a->key_pressed = a->text_len = 0;
}

void android_backend_render(AndroidBackend *a, const DrawCmd *cmds, int cmd_count,
                            const uint8_t *text_buf, int text_len, UIFrameStats *out_stats) {
  if (!a || !a->window)
    return;
  if (a->use_gpu && a->gpu_attached) {
    android_gpu_render(a, cmds, cmd_count, text_buf, text_len, out_stats);
    return;
  }
  if (!a->cpu)
    return;
  cpu_renderer_render(a->cpu, cmds, cmd_count, text_buf, text_len, out_stats);
  double p0 = android_now_ms();
  int stride_px = 0;
  const uint32_t *src = cpu_renderer_pixels(a->cpu, &stride_px);
  ANativeWindow_Buffer buf;
  ARect dirty = {0, 0, a->phys_w, a->phys_h};
  if (out_stats && out_stats->dirty_w > 0 && out_stats->dirty_h > 0) {
    dirty.left = out_stats->dirty_x;
    dirty.top = out_stats->dirty_y;
    dirty.right = out_stats->dirty_x + out_stats->dirty_w;
    dirty.bottom = out_stats->dirty_y + out_stats->dirty_h;
  }
  if (src && ANativeWindow_lock(a->window, &buf, &dirty) == 0) {
    uint32_t *dst = (uint32_t *)buf.bits;
    int copy_w = (a->phys_w < buf.width) ? a->phys_w : buf.width;
    int copy_h = (a->phys_h < buf.height) ? a->phys_h : buf.height;
    int x0 = dirty.left < 0 ? 0 : dirty.left;
    int x1 = dirty.right < copy_w ? dirty.right : copy_w;
    int span = x1 - x0;
    for (int y = dirty.top; y < dirty.bottom && y < copy_h; y++) {
      const uint32_t *__restrict srow = src + (size_t)y * (size_t)stride_px + x0;
      uint32_t *__restrict drow = dst + (size_t)y * (size_t)buf.stride + x0;
      int x = 0;
#if defined(__ARM_NEON) || defined(__aarch64__)
      for (; x + 8 <= span; x += 8) {
        uint8x8x4_t px = vld4_u8((const uint8_t *)(srow + x));
        uint8x8_t tmp = px.val[0];
        px.val[0] = px.val[2];
        px.val[2] = tmp;
        vst4_u8((uint8_t *)(drow + x), px);
      }
#endif
      for (; x < span; x++) {
        uint32_t p = srow[x];
        drow[x] = (p & 0xFF00FF00u) | ((p & 0x00FF0000u) >> 16) | ((p & 0x000000FFu) << 16);
      }
    }
    ANativeWindow_unlockAndPost(a->window);
  }
  double p1 = android_now_ms();
  a->last_render_ms = out_stats ? out_stats->render_ms : 0.0;
  a->last_present_ms = p1 - p0;
  if (out_stats)
    out_stats->present_ms = a->last_present_ms;
}

void android_backend_close(AndroidBackend *a) {
  if (!a)
    return;
  android_gpu_destroy_all(a);
  if (a->cpu)
    cpu_renderer_destroy(a->cpu);
  free(a);
}

const char *android_backend_detail(AndroidBackend *a) { return a ? a->detail : ""; }
#endif /* __ANDROID__ */
