// 画光要用的那点 WebGL2：编译着色器、离屏画布
export class Program {
  readonly id: WebGLProgram
  private at = new Map<string, WebGLUniformLocation | null>()

  constructor(private gl: WebGL2RenderingContext, vert: string, frag: string) {
    const id = this.id = gl.createProgram()
    for (const [type, source] of [[gl.VERTEX_SHADER, vert], [gl.FRAGMENT_SHADER, frag]] as const) {
      const s = gl.createShader(type)!
      gl.shaderSource(s, source)
      gl.compileShader(s)
      gl.attachShader(id, s)
      gl.deleteShader(s)
    }
    gl.linkProgram(id)
    if (gl.getProgramParameter(id, gl.LINK_STATUS) || gl.isContextLost()) return
    const logs = gl.getAttachedShaders(id)!.map((s) => gl.getShaderInfoLog(s))
    throw new Error([gl.getProgramInfoLog(id), ...logs].filter(Boolean).join('\n'))
  }

  use() { this.gl.useProgram(this.id); return this }

  /** 一到四个数各算各的；数组整个传，size 是几个数一组 */
  set(name: string, ...v: number[]) {
    const { gl } = this, at = this.where(name)
    if (v.length === 1) gl.uniform1f(at, v[0]!)
    else if (v.length === 2) gl.uniform2f(at, v[0]!, v[1]!)
    else if (v.length === 3) gl.uniform3f(at, v[0]!, v[1]!, v[2]!)
    else gl.uniform4f(at, v[0]!, v[1]!, v[2]!, v[3]!)
    return this
  }
  int(name: string, v: number) { this.gl.uniform1i(this.where(name), v); return this }
  vec4s(name: string, v: Float32Array) { this.gl.uniform4fv(this.where(name), v); return this }

  private where(name: string) {
    if (!this.at.has(name)) this.at.set(name, this.gl.getUniformLocation(this.id, name))
    return this.at.get(name)!
  }
}

/** 离屏的画布，亮度可以超过 1，光叠起来才不会糊成一片白 */
export class Target {
  readonly texture: WebGLTexture
  private buffer: WebGLFramebuffer
  width = 0
  height = 0

  constructor(private gl: WebGL2RenderingContext) {
    this.texture = gl.createTexture()
    this.buffer = gl.createFramebuffer()
    gl.bindTexture(gl.TEXTURE_2D, this.texture)
    for (const [k, v] of [[gl.TEXTURE_MIN_FILTER, gl.LINEAR], [gl.TEXTURE_MAG_FILTER, gl.LINEAR], [gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE], [gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE]] as const) gl.texParameteri(gl.TEXTURE_2D, k, v)
    gl.bindFramebuffer(gl.FRAMEBUFFER, this.buffer)
    gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.TEXTURE_2D, this.texture, 0)
  }

  resize(width: number, height: number) {
    const { gl } = this, w = Math.max(1, Math.round(width)), h = Math.max(1, Math.round(height))
    if (w === this.width && h === this.height) return
    this.width = w
    this.height = h
    gl.bindTexture(gl.TEXTURE_2D, this.texture)
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA16F, w, h, 0, gl.RGBA, gl.HALF_FLOAT, null)
  }

  /** 接下来都画到这里 */
  bind() {
    this.gl.bindFramebuffer(this.gl.FRAMEBUFFER, this.buffer)
    this.gl.viewport(0, 0, this.width, this.height)
  }
}

export function bindTextures(gl: WebGL2RenderingContext, ...textures: WebGLTexture[]) {
  textures.forEach((t, i) => {
    gl.activeTexture(gl.TEXTURE0 + i)
    gl.bindTexture(gl.TEXTURE_2D, t)
  })
}

/** 盖住整块画布的一个大三角形，不用传顶点 */
export const COVER = `#version 300 es
void main() { gl_Position = vec4(gl_VertexID == 1 ? 3. : -1., gl_VertexID == 2 ? 3. : -1., 0., 1.); }`
