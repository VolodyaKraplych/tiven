#include "../common/ui_common.h"
#include "texture_cache.h"

#include <stdlib.h>
#include <string.h>
#ifdef _WIN32
#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#include <windows.h>
static INIT_ONCE g_tex_once = INIT_ONCE_STATIC_INIT;
static CRITICAL_SECTION g_tex_mu;
static BOOL CALLBACK tex_mu_init(PINIT_ONCE o, PVOID p, PVOID *c) {
  (void)o;
  (void)p;
  (void)c;
  InitializeCriticalSection(&g_tex_mu);
  return TRUE;
}
#define TEX_LOCK()                                                                                 \
  do {                                                                                             \
    InitOnceExecuteOnce(&g_tex_once, tex_mu_init, NULL, NULL);                                     \
    EnterCriticalSection(&g_tex_mu);                                                               \
  } while (0)
#define TEX_UNLOCK() LeaveCriticalSection(&g_tex_mu)
#else
#include <pthread.h>
static pthread_mutex_t g_tex_mu = PTHREAD_MUTEX_INITIALIZER;
#define TEX_LOCK() pthread_mutex_lock(&g_tex_mu)
#define TEX_UNLOCK() pthread_mutex_unlock(&g_tex_mu)
#endif

#define UI_TEX_MAX_DIM 16384

static UITexture g_textures[UI_MAX_TEXTURES];
static uint32_t g_tex_ver = 1;

static uint32_t next_tex_version_locked(void) {
  uint32_t v = g_tex_ver++;
  if (v == 0)
    v = g_tex_ver++;
  return v;
}

uint32_t ui_texture_create(int w, int h, const uint8_t *rgba) {
  if (w <= 0 || h <= 0 || w > UI_TEX_MAX_DIM || h > UI_TEX_MAX_DIM || !rgba)
    return 0;
  TEX_LOCK();
  for (int i = 1; i < UI_MAX_TEXTURES; i++) {
    if (!g_textures[i].in_use) {
      size_t bytes = (size_t)w * (size_t)h * 4u;
      uint8_t *copy = (uint8_t *)malloc(bytes);
      if (!copy) {
        TEX_UNLOCK();
        return 0;
      }
      memcpy(copy, rgba, bytes);
      g_textures[i].in_use = 1;
      g_textures[i].w = w;
      g_textures[i].h = h;
      g_textures[i].version = next_tex_version_locked();
      g_textures[i].rgba = copy;
      TEX_UNLOCK();
      return (uint32_t)i;
    }
  }
  TEX_UNLOCK();
  return 0;
}

int ui_texture_update(uint32_t tex_id, int w, int h, const uint8_t *rgba) {
  if (tex_id == 0 || tex_id >= UI_MAX_TEXTURES || w <= 0 || h <= 0 || w > UI_TEX_MAX_DIM ||
      h > UI_TEX_MAX_DIM || !rgba)
    return 0;
  TEX_LOCK();
  UITexture *tex = &g_textures[tex_id];
  if (!tex->in_use) {
    TEX_UNLOCK();
    return 0;
  }
  size_t bytes = (size_t)w * (size_t)h * 4u;
  if (tex->w == w && tex->h == h && tex->rgba) {
    memcpy(tex->rgba, rgba, bytes);
  } else {
    uint8_t *buf = (uint8_t *)realloc(tex->rgba, bytes);
    if (!buf) {
      TEX_UNLOCK();
      return 0;
    }
    memcpy(buf, rgba, bytes);
    tex->rgba = buf;
    tex->w = w;
    tex->h = h;
  }
  tex->version = next_tex_version_locked();
  TEX_UNLOCK();
  return 1;
}

void ui_texture_destroy(uint32_t tex_id) {
  if (tex_id == 0 || tex_id >= UI_MAX_TEXTURES)
    return;
  TEX_LOCK();
  if (g_textures[tex_id].in_use) {
    free(g_textures[tex_id].rgba);
    memset(&g_textures[tex_id], 0, sizeof(UITexture));
  }
  TEX_UNLOCK();
}

void ui_texture_shutdown(void) {
  TEX_LOCK();
  for (int i = 1; i < UI_MAX_TEXTURES; i++) {
    if (g_textures[i].in_use) {
      free(g_textures[i].rgba);
      memset(&g_textures[i], 0, sizeof(UITexture));
    }
  }
  TEX_UNLOCK();
}

const UITexture *ui_texture_get(uint32_t tex_id) {
  if (tex_id == 0 || tex_id >= UI_MAX_TEXTURES)
    return NULL;
  if (!g_textures[tex_id].in_use || !g_textures[tex_id].rgba)
    return NULL;
  return &g_textures[tex_id];
}
