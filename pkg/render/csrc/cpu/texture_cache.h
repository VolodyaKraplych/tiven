#ifndef TEXTURE_CACHE_H
#define TEXTURE_CACHE_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

#define UI_MAX_TEXTURES 128

typedef struct {
  int in_use;
  int w;
  int h;
  uint32_t version;
  uint8_t *rgba; /* straight RGBA8888 */
} UITexture;

const UITexture *ui_texture_get(uint32_t tex_id);

#ifdef __cplusplus
}
#endif

#endif /* TEXTURE_CACHE_H */
