#version 300 es
// 一个方向上的高斯模糊，横竖各来一次。画到更小的画布上时顺便缩小
precision highp float;
uniform sampler2D uFrom;
uniform vec2 uSize;   // 画到多大的画布上
uniform vec2 uStep;   // 往哪个方向、一步多远，按贴图的比例算
out vec4 colour;
void main() {
  vec2 at = gl_FragCoord.xy / uSize;
  vec4 sum = texture(uFrom, at) * .227027;
  sum += (texture(uFrom, at + uStep * 1.384615) + texture(uFrom, at - uStep * 1.384615)) * .316216;
  sum += (texture(uFrom, at + uStep * 3.230769) + texture(uFrom, at - uStep * 3.230769)) * .070270;
  colour = sum;
}
