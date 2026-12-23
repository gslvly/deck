#version 300 es
precision highp float;
uniform float uThin;
in vec3 vLight;
in float vAcross;
out vec4 colour;
void main() {
  float d = vAcross / uThin;
  colour = vec4(vLight * exp(-d * d), 1.);
}
