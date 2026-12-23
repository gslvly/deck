// 把光丝画出来：先画线，再晕开，最后和玻璃合在一起。标题栏、右下角入口、空着的终端屏都用它。只管按给的样子画一帧
import blurFrag from './blur.frag?raw'
import { bindTextures, COVER, Program, Target } from './gl'
import glassFrag from './glass.frag?raw'
import { LAP, type Picture } from './picture'
import strandsFrag from './strands.frag?raw'
import strandsVert from './strands.vert?raw'

const STRANDS = 6, TABS = 24, STEP = 4

export class Stage {
  private gl: WebGL2RenderingContext
  private strands!: Program
  private blur!: Program
  private glass!: Program
  private scene!: Target
  private half!: [Target, Target]
  private eighth!: [Target, Target]
  private tint = new Float32Array(STRANDS * 4)
  private shade = new Float32Array(STRANDS * 4)
  private motion = new Float32Array(STRANDS * 4)
  private tabs = new Float32Array(TABS * 4)
  private glow = new Float32Array(TABS * 4)
  private width = 0
  private height = 0
  private density = 1

  /** 显卡重启、终端开得太多时，浏览器会收走画布，过后再还。这中间画不了 */
  onLost = () => {}
  onBack = () => {}

  /** fibres 是一束里有几根线。显卡用不了时抛错，由外面换成不带光的样子 */
  constructor(private canvas: HTMLCanvasElement, private fibres = 14) {
    const gl = canvas.getContext('webgl2', { alpha: true, antialias: false, depth: false, stencil: false, powerPreference: 'high-performance' })
    if (!gl || !gl.getExtension('EXT_color_buffer_float')) throw new Error('这台机器的显卡画不了光')
    this.gl = gl
    this.build()
    canvas.addEventListener('webglcontextlost', (e) => { e.preventDefault(); this.onLost() }) // 不拦就不会还了
    canvas.addEventListener('webglcontextrestored', () => {
      gl.getExtension('EXT_color_buffer_float')
      this.build()
      this.resize(this.width, this.height, this.density)
      this.onBack()
    })
  }

  private build() {
    const { gl } = this
    gl.bindVertexArray(gl.createVertexArray())
    this.strands = new Program(gl, strandsVert, strandsFrag)
    this.blur = new Program(gl, COVER, blurFrag)
    this.glass = new Program(gl, COVER, glassFrag)
    this.scene = new Target(gl)
    this.half = [new Target(gl), new Target(gl)]
    this.eighth = [new Target(gl), new Target(gl)]
  }

  resize(width: number, height: number, density: number) {
    Object.assign(this, { width, height, density })
    const w = Math.round(width * density), h = Math.round(height * density)
    if (this.canvas.width !== w) this.canvas.width = w
    if (this.canvas.height !== h) this.canvas.height = h
    this.canvas.style.width = `${width}px`
    this.canvas.style.height = `${height}px`
    this.scene.resize(w, h)
    this.half.forEach((t) => t.resize(w / 2, h / 2))
    this.eighth.forEach((t) => t.resize(w / 6, h / 6))
  }

  draw(p: Picture) {
    const { gl, width, height, density } = this
    if (!width || !height || gl.isContextLost()) return
    this.drawStrands(p)
    gl.disable(gl.BLEND)
    this.spread(this.scene, this.half, 1.1)
    this.spread(this.half[0], this.eighth, 1.5)

    gl.bindFramebuffer(gl.FRAMEBUFFER, null)
    gl.viewport(0, 0, this.canvas.width, this.canvas.height)
    bindTextures(gl, this.scene.texture, this.half[0].texture, this.eighth[0].texture)
    const list = p.tabs?.slice(0, TABS) ?? []
    list.forEach(({ box: b, tint, power }, i) => { this.tabs.set([b.x, b.y, b.w, b.h], i * 4); this.glow.set([...tint, power], i * 4) })
    const { lens, tray, floor, view } = p
    this.glass.use().int('uScene', 0).int('uSoft', 1).int('uWide', 2).int('uTabs', list.length)
      .set('uSize', width, height).set('uDensity', density).set('uTime', p.time % 1)
      .set('uTray', tray?.x ?? 0, tray?.y ?? 0, tray?.w ?? 0, tray?.h ?? 1).set('uView', view?.left ?? -100, view?.right ?? width + 100)
      .vec4s('uTab', this.tabs).vec4s('uGlow', this.glow)
      .set('uFloor', floor?.left ?? 0, floor?.right ?? 0, floor?.y ?? height).set('uLensOn', lens?.on ?? 0).set('uLens', lens?.box.x ?? 0, lens?.box.y ?? 0, lens?.box.w ?? 1, lens?.box.h ?? 1)
      .set('uLensGlow', ...(lens?.tint ?? [0, 0, 0]) as [number, number, number], lens?.power ?? 0)
    gl.drawArrays(gl.TRIANGLES, 0, 3)
  }

  private drawStrands(p: Picture) {
    const { gl, width, height, density } = this, { mark, road, pluck, sway } = p
    this.scene.bind()
    gl.clearColor(0, 0, 0, 0)
    gl.clear(gl.COLOR_BUFFER_BIT)
    gl.enable(gl.BLEND)
    gl.blendFunc(gl.ONE, gl.ONE)
    const list = p.strands.slice(0, STRANDS), middle = (list.length - 1) / 2
    list.forEach((s, i) => { this.tint.set([...s.tint, s.presence], i * 4); this.shade.set([...s.shade, s.mark], i * 4); this.motion.set([s.energy, s.phase, s.seed, i - middle], i * 4) })
    const start = -2 * Math.PI * mark.r - mark.x - 40, steps = Math.ceil((road.end - mark.x - start) / STEP) + 1
    this.strands.use().set('uSize', width, height).set('uTime', p.time % LAP).set('uReach', p.reach).set('uThin', density > 1.4 ? 0.62 : 0.8).set('uStart', start).set('uStep', STEP).set('uFade', road.fade ?? 280)
      .set('uMark', mark.x, mark.y, mark.r).set('uRoad', road.text, road.from, road.to, road.end).set('uLevel', p.level).set('uSway', sway?.size ?? 1, 1 / (sway?.length ?? 1), sway?.left ?? 0)
      .vec4s('uTint', this.tint).vec4s('uShade', this.shade).vec4s('uMotion', this.motion).set('uPluck', pluck?.x ?? 0, pluck?.by ?? 0, pluck?.width ?? 1).int('uFibres', this.fibres)
    gl.drawArraysInstanced(gl.TRIANGLE_STRIP, 0, steps * 2, list.length * this.fibres)
  }

  /** 缩小、模糊，结果在 pair[0] */
  private spread(from: Target, pair: [Target, Target], reach: number) {
    const { gl } = this, [a, b] = pair
    this.blur.use().int('uFrom', 0).set('uSize', a.width, a.height)
    b.bind()
    bindTextures(gl, from.texture)
    this.blur.set('uStep', reach / a.width, 0)
    gl.drawArrays(gl.TRIANGLES, 0, 3)
    a.bind()
    bindTextures(gl, b.texture)
    this.blur.set('uStep', 0, reach / a.height)
    gl.drawArrays(gl.TRIANGLES, 0, 3)
  }
}
