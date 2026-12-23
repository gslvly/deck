#version 300 es
// 把光丝、辉光合起来，标签那几块是玻璃：没激活的只是磨砂，激活的是一块会滑动的透镜
precision highp float;
uniform sampler2D uScene, uSoft, uWide;
uniform vec2 uSize;
uniform float uDensity, uTime;
uniform vec4 uTray;        // 放标签的那条磨砂玻璃：左、上、宽、高
uniform vec2 uView;        // 标签露得出来的那一段：从哪到哪
uniform int uTabs;
uniform vec4 uTab[24];
uniform vec4 uGlow[24];    // 这个会话的颜色、多亮
uniform vec4 uLens;        // 激活的那块
uniform vec4 uLensGlow;
uniform float uLensOn;
uniform vec3 uFloor;       // 下面那块屏的上沿：左、右、高度
out vec4 colour;

float box(vec2 p, vec4 r) {
  vec2 h = r.zw * .5, q = abs(p - r.xy - h) - h + h.y;
  return length(max(q, 0.)) + min(max(q.x, q.y), 0.) - h.y;
}
vec2 slope(vec2 p, vec4 r) {
  vec2 e = vec2(.6, 0.);
  return normalize(vec2(box(p + e.xy, r) - box(p - e.xy, r), box(p + e.yx, r) - box(p - e.yx, r)) + 1e-5);
}
vec2 uv(vec2 p) { return vec2(p.x, uSize.y - p.y) / uSize; }
vec3 sharp(vec2 p) { return texture(uScene, uv(p)).rgb; }
vec3 soft(vec2 p) { return texture(uSoft, uv(p)).rgb; }
vec3 wide(vec2 p) { return texture(uWide, uv(p)).rgb; }
// 标签滚到两头就淡掉，和页面上的字一起；滚出去的不画
float shown(float x) { return smoothstep(uView.x, uView.x + 28., x) * (1. - smoothstep(uView.y - 28., uView.y, x)); }
float noise(vec2 p) { return fract(sin(dot(p, vec2(12.9898, 78.233))) * 43758.5453); }

void main() {
  vec2 p = vec2(gl_FragCoord.x, uSize.y * uDensity - gl_FragCoord.y) / uDensity;
  vec3 open_ = sharp(p) + soft(p) * .55 + wide(p) * .5;
  vec3 col = open_;

  float cover = 0.;
  // 光丝从左边钻进磨砂玻璃，在里面散成一片，从右边出来
  float tray = box(p, uTray);
  if (uTray.z > 0. && tray < 1.) {
    float on = 1. - smoothstep(-.6, .6, tray), depth = -tray, ends = min(p.x - uTray.x, uTray.x + uTray.z - p.x);
    vec2 n = slope(p, uTray);
    vec3 frosted = soft(p) * .1 + wide(p) * .34 + (sharp(p) * .5 + soft(p) * .5) * exp(-max(ends, 0.) / 9.);
    for (int i = 0; i < uTabs; i++) {
      float d = box(p, uTab[i]);
      if (d < 8.) frosted += uGlow[i].rgb * uGlow[i].a * .045 * (1. - smoothstep(-8., 8., d)) * shown(p.x);
    }
    float rim = exp(-pow((depth - .7) / .6, 2.)), key = pow(max(-n.y, 0.), 2.);
    frosted += vec3(.86, .91, 1.) * (.022 + rim * (.035 + .07 * key)) + rim * (wide(p) * .9 + soft(p) * .5);
    col = mix(col, frosted, on);
    cover = on * .3;
  }

  float lens = uLensOn * shown(p.x);
  if (lens > 0.) {
    float d = box(p, uLens), depth = -d, on = (1. - smoothstep(-.6, .6, d)) * lens;
    if (d < 14.) col += uLensGlow.rgb * uLensGlow.a * .05 * exp(-max(d, 0.) / 5.) * (1. - on) * lens;
    if (on > 0.) {
      vec2 n = slope(p, uLens);
      float u = (p.x - uLens.x) / uLens.z, v = (p.y - uLens.y) / uLens.w;
      // 边上一圈像透镜，把外面的光弯进来，红绿蓝弯得略有不同
      float bend = 1. - smoothstep(0., 11., depth);
      bend *= bend;
      vec3 through;
      for (int c = 0; c < 3; c++) {
        vec2 q = p - n * bend * (8. + float(c) * .9);
        through[c] = mix(soft(q)[c] * .16 + wide(q)[c] * .42, sharp(q)[c] * .55 + soft(q)[c] * .6, bend);
      }
      vec3 glass = vec3(.86, .91, 1.) * (.098 - .045 * v);
      // 光从左上来：上沿一道细亮边，右下角一点反光，边缘还带着光丝的颜色
      float rim = exp(-pow((depth - .75) / .62, 2.));
      float key = pow(max(dot(n, normalize(vec2(-.45, -1.))), 0.), 1.6), back = pow(max(dot(n, normalize(vec2(.5, 1.))), 0.), 3.);
      float left = exp(-u * uLens.z / 13.), right = .5 * exp(-(1. - u) * uLens.z / 13.);
      glass += rim * (vec3(.92, .96, 1.) * (.05 + .3 * key + .08 * back) + (wide(p + n * 3.) + soft(p + n * 2.) * .5) * (.12 + .8 * max(left, right)));
      glass += uLensGlow.rgb * uLensGlow.a * (.03 + .12 * exp(-u * uLens.z / 30.) + .05 * right);
      col = mix(col, glass + through, on);
      cover = max(cover, on * .5);
    }
  }

  // 激活的标签把光漏到下面那块屏的上沿，看得出是哪张标签的内容
  if (uLensOn > 0. && p.y > uFloor.z - 1.) {
    float away = (p.x - uLens.x - uLens.z * .5) / (uLens.z * .5 + 26.), pool = exp(-away * away * 1.6) * uLensOn;
    pool *= smoothstep(uFloor.x + 4., uFloor.x + 26., p.x) * (1. - smoothstep(uFloor.y - 26., uFloor.y - 4., p.x)) * smoothstep(uView.x - 30., uView.x + 28., p.x) * (1. - smoothstep(uView.y - 28., uView.y + 30., p.x));
    vec3 lit = mix(vec3(.62, .7, .84), uLensGlow.rgb, min(uLensGlow.a, 1.) * .8);
    float below = p.y - uFloor.z;
    col += lit * pool * (.5 * exp(-pow((below - .5) / .55, 2.)) + .055 * exp(-max(below, 0.) / 5.) * step(0., below));
  }

  col = 1. - exp(-max(col, 0.) * 1.25);
  col += (noise(gl_FragCoord.xy + uTime * 61.) - .5) / 255.;
  col = clamp(col, 0., 1.);
  colour = vec4(col, max(cover, max(col.r, max(col.g, col.b))));
}
