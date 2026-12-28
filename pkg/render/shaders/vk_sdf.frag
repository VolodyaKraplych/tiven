#version 450

layout(set = 0, binding = 1) uniform sampler2D u_font;
layout(set = 0, binding = 2) uniform sampler2D u_img;
layout(set = 0, binding = 3) uniform sampler2D u_backdrop;

layout(location = 0) in vec2 v_local;
layout(location = 1) in vec2 v_size;
layout(location = 2) in vec4 v_c1;
layout(location = 3) in vec4 v_c2;
layout(location = 4) in vec4 v_bc;
layout(location = 5) in vec4 v_params;
layout(location = 6) in vec2 v_uv;
layout(location = 7) in vec2 v_atlas_uv;
layout(location = 8) in vec2 v_screen_uv;
layout(location = 9) flat in uint v_mode;
layout(location = 10) flat in float v_extra;

layout(location = 0) out vec4 fragColor;

float sdRoundedBox(vec2 p, vec2 b, float r) {
    vec2 q = abs(p) - b + vec2(r);
    return length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - r;
}

void main() {
    // 6: Glass with dual-pass Kawase backdrop blur
    if (v_mode == 6u) {
        vec2 halfSize = v_size * 0.5;
        float r = min(v_params.x, min(halfSize.x, halfSize.y));
        float d = sdRoundedBox(v_local - halfSize, halfSize, r);
        float aa = 1.0 - smoothstep(-0.5, 0.5, d);
        vec3 bd = texture(u_backdrop, clamp(v_screen_uv, vec2(0.002), vec2(0.998))).rgb;
        float diag = clamp(1.0 - (v_uv.x * 0.35 + v_uv.y * 0.85), 0.0, 1.0);
        float sheen = pow(diag, 2.2) * 0.24;
        float topRim = exp(-max(v_local.y, 0.0) * 0.12) * 0.18;
        float grain = (fract(sin(dot(floor(gl_FragCoord.xy), vec2(12.9898, 78.233))) * 43758.5453) - 0.5) * 0.032;
        vec3 baseRgb = mix(bd, v_c1.rgb, v_c1.a) + v_c2.rgb * (sheen + topRim) + vec3(grain);
        vec4 col = vec4(clamp(baseRgb, 0.0, 1.0), 1.0);
        float bw = v_params.y;
        if (bw > 0.0) {
            float bmix = smoothstep(-bw - 0.5, -bw + 0.5, d);
            float rimBoost = mix(1.35, 0.72, clamp(v_uv.y, 0.0, 1.0));
            vec4 rimCol = vec4(clamp(v_bc.rgb * rimBoost, 0.0, 1.0), v_bc.a);
            col = mix(col, rimCol, bmix);
        }
        fragColor = vec4(col.rgb, col.a * aa);
        return;
    }

    // 5: Shadow (analytical soft SDF drop shadow)
    if (v_mode == 5u) {
        vec2 halfBox = v_params.xy;
        float blur = max(v_params.z, 1.0);
        float r = min(v_params.w, min(halfBox.x, halfBox.y));
        float d = sdRoundedBox(v_local - v_size * 0.5, halfBox, r);
        float a = 1.0 - smoothstep(-blur * 0.35, blur * 1.45, d);
        a = a * a;
        fragColor = vec4(v_c1.rgb, v_c1.a * a);
        return;
    }

    // 4: TextSDF (resolution-independent signed distance field text)
    if (v_mode == 4u) {
        float sd = texture(u_font, v_atlas_uv).r;
        float fw = clamp(fwidth(sd), 0.015, 0.25);
        float aa = smoothstep(0.5 - fw, 0.5 + fw, sd);
        fragColor = vec4(v_c1.rgb, v_c1.a * aa);
        return;
    }

    // 3: Line (anti-aliased capsule SDF)
    if (v_mode == 3u) {
        vec2 a = v_params.xy;
        vec2 b = v_params.zw;
        vec2 pa = v_local - a;
        vec2 ba = b - a;
        float h = clamp(dot(pa, ba) / max(dot(ba, ba), 0.0001), 0.0, 1.0);
        float d = length(pa - ba * h) - v_extra;
        float aa = 1.0 - smoothstep(-0.65, 0.65, d);
        fragColor = vec4(v_c1.rgb, v_c1.a * aa);
        return;
    }

    // 2: Image (rounded RGBA texture)
    if (v_mode == 2u) {
        vec2 halfSize = v_size * 0.5;
        float r = min(v_params.x, min(halfSize.x, halfSize.y));
        float d = sdRoundedBox(v_local - halfSize, halfSize, r);
        float aa = 1.0 - smoothstep(-0.5, 0.5, d);
        vec4 tex = texture(u_img, v_uv) * v_c1;
        fragColor = vec4(tex.rgb, tex.a * aa);
        return;
    }

    // 1: Text (gamma-compensated R8 bitmap glyph atlas)
    if (v_mode == 1u) {
        float mask = texture(u_font, v_atlas_uv).r;
        float lum = dot(v_c1.rgb, vec3(0.2126, 0.7152, 0.0722));
        float alpha = pow(mask, mix(0.86, 1.12, lum));
        fragColor = vec4(v_c1.rgb, v_c1.a * alpha);
        return;
    }

    // 0: Rect (rounded box with vertical gradient and border)
    vec2 halfSize = v_size * 0.5;
    float r = min(v_params.x, min(halfSize.x, halfSize.y));
    float d = sdRoundedBox(v_local - halfSize, halfSize, r);
    float aa = 1.0 - smoothstep(-0.5, 0.5, d);
    vec4 fill = mix(v_c1, v_c2, clamp(v_uv.y, 0.0, 1.0));
    float bw = v_params.y;
    vec4 col = fill;
    if (bw > 0.0) {
        float bmix = smoothstep(-bw - 0.5, -bw + 0.5, d);
        col = mix(fill, v_bc, bmix);
    }
    fragColor = vec4(col.rgb, col.a * aa);
}
