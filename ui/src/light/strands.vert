#version 300 es
// 一根光丝，一笔画成：从左边进来，绕一圈，贴着文字底下过去，穿过标签，到右边散开。
// 每束里有很多根细线，绕着同一条中线扭转；每一根是一次实例，顶点沿着它走
precision highp float;
uniform vec2 uSize;        // 画布大小
uniform float uTime, uReach, uThin, uStart, uStep, uFade;
uniform vec3 uMark;        // 那一圈的圆心和半径
uniform vec4 uRoad;        // 文字右边、第一个标签左边、标签右边、尽头
uniform float uLevel;      // 穿过标签时的高度；在文字底下时和圈底一样低
uniform vec3 uSway;        // 摆幅、疏密、圈左边放开多少
uniform vec4 uTint[6];     // 颜色、在场多少
uniform vec4 uShade[6];    // 扭到背面时的颜色、在圈那里多亮
uniform vec4 uMotion[6];   // 能量、相位、种子、第几条道
uniform vec3 uPluck;       // 被鼠标拨开：x、往上下多少、多宽
uniform int uFibres;
out vec3 vLight;
out float vAcross;

// 时间和相位每过 40π 归零一次（见 picture.ts 的 LAP），所以下面乘的数都得是 0.05 的倍数，归零时才接得上
const float PI = 3.14159265, LAP = 40. * PI, GAP = 1040., RUN = 14. * GAP / LAP;
float hash(float n) { return fract(sin(n * 91.3458) * 47453.5453); }

// 在 x 处能摆多开：文字底下几乎不动，标签里收着，标签右边放开
float swing(float x) {
  if (x < uMark.x) return .05 + uSway.z * smoothstep(0., 320., uMark.x - x);
  float gap = smoothstep(uRoad.x, uRoad.x + 46., x) * (1. - smoothstep(uRoad.y - 46., uRoad.y - 4., x));
  float inside = smoothstep(uRoad.y - 12., uRoad.y + 12., x);
  float loose = smoothstep(uRoad.z - 4., uRoad.z + 230., x);
  return .05 + .42 * gap + .17 * inside + .78 * loose;
}

// 沿着线走到 u 处，第 s 根（-1 到 1）在哪；z 是朝着人还是背着人
vec3 place(float u, float s, vec4 m) {
  float E = m.x, ph = m.y, seed = m.z, R = uMark.z, loop = 2. * PI * R, low = uMark.y + R;
  if (u > -loop && u < 0.) {
    float a = .5 * PI - u / R, away = pow(sin(PI * -u / loop), 2.); // 两头要平着接上直线，所以越到两头越不歪
    vec3 q = vec3(cos(a), sin(a), 0.) * (R + s * uSway.x * .8);
    float ax = .5 * PI + .6 * sin(seed * 1.31 + uTime * .25), tilt = away * (.74 + .26 * sin(uTime * .5 + seed * 1.3)); // 绕着竖直附近的轴转，只会变窄，不会被压扁
    vec3 axis = vec3(cos(ax), sin(ax), 0.);
    q = q * cos(tilt) + cross(axis, q) * sin(tilt) + axis * dot(axis, q) * (1. - cos(tilt));
    return vec3(uMark.xy + q.xy, q.z / R);
  }
  float gone = u < 0. ? -loop - u : u, x = u < 0. ? uMark.x - gone : uMark.x + u;
  float o = swing(x) * smoothstep(0., 60., gone), loose = smoothstep(uRoad.z, uRoad.w, x), k = x * uSway.y;
  float y = mix(low, uLevel, smoothstep(uRoad.x - 8., uRoad.y - 2., x));
  y += o * E * uSway.x * (8.6 * sin(k * .0118 - ph + seed) + 3.6 * sin(k * .0273 - ph * 1.85 + seed * 1.7 + s * .6) + 1.3 * sin(k * .059 - ph * 2.9 + seed * 2.3 + s * 1.3));
  float phi = k * .0088 - ph * .55 + seed * .8 + s * .55;
  y += s * o * uSway.x * (.3 + 9.5 * E) * (1. + .7 * loose) * cos(phi) + s * uSway.x * .8 * (1. - smoothstep(0., 60., gone)); // 后一半是接上圈里的位置
  y += m.w * 1.2 * smoothstep(0., 30., gone) * (1. - .6 * o);
  float near = (x - uPluck.x) / uPluck.z;
  y += uPluck.y * exp(-near * near) * (.7 + .3 * s);
  return vec3(x, y, s * sin(phi));
}

void main() {
  int bundle = gl_InstanceID / uFibres, k = gl_InstanceID % uFibres;
  vec4 m = uMotion[bundle], tint = uTint[bundle];
  float E = m.x, ph = m.y, seed = m.z, id = float(k) + seed * 17., loop = 2. * PI * uMark.z;
  float s = (float(k) + .5) / float(uFibres) * 2. - 1.;
  float u = float(gl_VertexID >> 1) * uStep + uStart, side = float(gl_VertexID & 1) * 2. - 1.;
  vec3 a = place(u, s, m), b = place(u + .6, s, m);
  vec2 along = normalize(b.xy - a.xy + 1e-5), across = vec2(-along.y, along.x);

  // 高光顺着线流：一层宽的绸缎光，一层窄的、跑得快的。光点在每根线上先后不一样，合起来像彗星
  float sheen = pow(.5 + .5 * sin(u * uSway.y * .0098 - ph * 1.45 + s * 2.4 + seed), 3.);
  float behind = mod(ph * RUN + seed * 310. - u - s * s * 46. - 170. * hash(id * 3.7), GAP);
  float spark = exp(-behind / 74.) * smoothstep(0., 16., behind) * pow(hash(id * 5.1), 2.);
  float calm = 1. - smoothstep(0., .12, E), weight = .3 + .7 * hash(id * 1.7);
  float body = mix((.16 + .84 * sheen) * (.55 + .45 * a.z), .32, calm) * weight;
  float light = body * mix(.74, .11, calm) + spark * mix(1.3, 0., calm);

  // 刚打开时一笔画过去，笔尖最亮
  float head = uReach - u;
  light += exp(-head * head / 900.) * 1.6 * step(0., head) * step(uReach, uRoad.w);
  if (u < 0. && u > -loop) light *= mix(.36, 1.3, calm) * (.4 + .7 * smoothstep(-1., 1., a.z) * 1.6);
  light *= mix(uShade[bundle].a, 1., smoothstep(0., 110., u));
  float end = uRoad.w - uFade * .5 * hash(id * 2.9);
  float fade = smoothstep(0., 24., u - uStart) * (1. - smoothstep(end - uFade, end, a.x)) * smoothstep(0., 10., head);

  vec3 silk = mix(uShade[bundle].rgb, tint.rgb, smoothstep(-.8, .8, a.z + s * .5));
  vLight = mix(silk, tint.rgb, calm) * tint.a * light * fade;
  vAcross = side * uThin * 3.;
  vec2 p = a.xy + across * vAcross;
  gl_Position = vec4(p.x / uSize.x * 2. - 1., 1. - p.y / uSize.y * 2., 0., 1.);
}
