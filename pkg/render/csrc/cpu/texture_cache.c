#include "../common/ui_common.h"
#include "texture_cache.h"

#include <stdlib.h>
#include <string.h>

static UITexture g_textures[UI_MAX_TEXTURES];
static uint32_t g_tex_ver = 1;

static uint32_t next_tex_version(void) {
  uint32_t v = g_tex_ver++;
  if (v == 0)
    v = g_tex_ver++;
  return v;
}

uint32_t ui_texture_create(int w, int h, const uint8_t *rgba) {
  if (w <= 0 || h <= 0 || !rgba)
    return 0;
  for (int i = 1; i < UI_MAX_TEXTURES; i++) {
    if (!g_textures[i].in_use) {
      size_t bytes = (size_t)w * (size_t)h * 4u;
      uint8_t *copy = (uint8_t *)malloc(bytes);
      if (!copy)
        return 0;
      memcpy(copy, rgba, bytes);
      g_textures[i].in_use = 1;
      g_textures[i].w = w;
      g_textures[i].h = h;
      g_textures[i].version = next_tex_version();
      g_textures[i].rgba = copy;
      return (uint32_t)i;
    }
  }
  return 0;
}

int ui_texture_update(uint32_t tex_id, int w, int h, const uint8_t *rgba) {
  if (tex_id == 0 || tex_id >= UI_MAX_TEXTURES || w <= 0 || h <= 0 || !rgba)
    return 0;
  UITexture *tex = &g_textures[tex_id];
  if (!tex->in_use)
    return 0;
  size_t bytes = (size_t)w * (size_t)h * 4u;
  if (tex->w == w && tex->h == h && tex->rgba) {
    memcpy(tex->rgba, rgba, bytes);
  } else {
    uint8_t *buf = (uint8_t *)realloc(tex->rgba, bytes);
    if (!buf)
      return 0;
    memcpy(buf, rgba, bytes);
    tex->rgba = buf;
    tex->w = w;
    tex->h = h;
  }
  tex->version = next_tex_version();
  return 1;
}

void ui_texture_destroy(uint32_t tex_id) {
  if (tex_id == 0 || tex_id >= UI_MAX_TEXTURES)
    return;
  if (g_textures[tex_id].in_use) {
    free(g_textures[tex_id].rgba);
    memset(&g_textures[tex_id], 0, sizeof(UITexture));
  }
}

void ui_texture_shutdown(void) {
  for (int i = 1; i < UI_MAX_TEXTURES; i++) {
    if (g_textures[i].in_use) {
      free(g_textures[i].rgba);
      memset(&g_textures[i], 0, sizeof(UITexture));
    }
  }
}

const UITexture *ui_texture_get(uint32_t tex_id) {
  if (tex_id == 0 || tex_id >= UI_MAX_TEXTURES)
    return NULL;
  if (!g_textures[tex_id].in_use || !g_textures[tex_id].rgba)
    return NULL;
  return &g_textures[tex_id];
}
