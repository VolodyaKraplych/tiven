#version 450

struct VkGpuInstance {
    vec4  rect;    // x, y, w, h (offset 0)
    vec4  clip;    // cx0, cy0, cx1, cy1 (offset 16)
    vec4  params;  // p0, p1, p2, p3 (offset 32)
    uvec4 packed;  // c1_abgr, c2_abgr, bc_abgr (or half_w bits for Line), meta (offset 48)
};

layout(std430, set = 0, binding = 0) readonly buffer InstBuf {
    VkGpuInstance insts[];
};

layout(push_constant) uniform PC {
    vec2 res;
} pc;

layout(location = 0) out vec2 v_local;
layout(location = 1) out vec2 v_size;
layout(location = 2) out vec4 v_c1;
layout(location = 3) out vec4 v_c2;
layout(location = 4) out vec4 v_bc;
layout(location = 5) out vec4 v_params;
layout(location = 6) out vec2 v_uv;
layout(location = 7) out vec2 v_atlas_uv;
layout(location = 8) out vec2 v_screen_uv;
layout(location = 9) flat out uint v_mode;
layout(location = 10) flat out float v_extra;

void main() {
    VkGpuInstance it = insts[gl_InstanceIndex];
    vec2 p0 = it.rect.xy;
    vec2 p1 = it.rect.xy + it.rect.zw;
    vec2 c0 = max(p0, it.clip.xy);
    vec2 c1 = min(p1, it.clip.zw);
    if (c0.x >= c1.x || c0.y >= c1.y) {
        gl_Position = vec4(2.0, 2.0, 0.0, 1.0);
        return;
    }

    const vec2 corners[6] = vec2[6](
        vec2(0.0, 0.0),
        vec2(1.0, 0.0),
        vec2(0.0, 1.0),
        vec2(1.0, 0.0),
        vec2(1.0, 1.0),
        vec2(0.0, 1.0)
    );
    vec2 corner = corners[gl_VertexIndex];
    vec2 pos = mix(c0, c1, corner);
    vec2 ndc = (pos / pc.res) * 2.0 - 1.0;
    gl_Position = vec4(ndc.x, ndc.y, 0.0, 1.0);

    vec2 local = pos - p0;
    vec2 t = local / max(it.rect.zw, vec2(0.0001));
    uint mode = it.packed.w & 0xFu;

    v_local = local;
    v_size = it.rect.zw;
    v_c1 = unpackUnorm4x8(it.packed.x);
    v_c2 = unpackUnorm4x8(it.packed.y);
    v_bc = unpackUnorm4x8(it.packed.z);
    v_params = it.params;
    v_uv = t;
    v_atlas_uv = (mode == 1u || mode == 4u) ? mix(it.params.xy, it.params.zw, t) : t;
    v_screen_uv = pos / pc.res;
    v_mode = mode;
    v_extra = (mode == 3u) ? uintBitsToFloat(it.packed.z) : 0.0;
}
