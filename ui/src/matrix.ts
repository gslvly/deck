// 小条背后的点阵屏：左边一格显示状态图案，其余的点随状态起波纹。
// 每个点亮得快、灭得慢（像荧光屏的余辉），图案切换和拖尾都靠它，不用另写过渡
export type State = 'idle' | 'busy' | 'approval' | 'done' | 'off'

const PITCH = 3, DOT = 2, ROWS = 13
const LEFT = 5, TOP = 3, WIDE = 11 // 图案在点阵里的位置
const FRAME = 50, BLINK = 530
type RGB = [number, number, number]
const COLORS: Record<State, RGB> = { idle: [214, 214, 206], busy: [84, 168, 255], approval: [255, 176, 58], done: [82, 214, 112], off: [158, 122, 78] }
const GLYPHS = {
  idle: ['##         ', ' ##        ', '  ##       ', '   ##      ', '  ##       ', ' ##        ', '##    #####'],
  approval: ['    ###    ', '    ###    ', '    ###    ', '    ###    ', '           ', '    ###    ', '    ###    '],
  done: ['          #', '         ##', '        ## ', '##     ##  ', ' ##   ##   ', '  ## ##    ', '   ###     '],
  off: ['           ', '  ##       ', '  ###   ## ', '#####  ####', '  ###   ## ', '  ##       ', '           '],
}
const lit = (g: string[], c: number, r: number) => g[r - TOP]?.[c - LEFT] === '#'
const rgba = (c: number[], a: number) => `rgba(${c.map(Math.round).join()},${a.toFixed(2)})`

/** 按屏幕缩放准备画布，之后都用 CSS 像素画 */
function prepare(canvas: HTMLCanvasElement, w: number, h: number) {
  const k = devicePixelRatio
  canvas.width = Math.round(w * k)
  canvas.height = Math.round(h * k)
  canvas.style.width = `${w}px`
  canvas.style.height = `${h}px`
  const g = canvas.getContext('2d')!
  g.scale(k, k)
  return g
}

/** 单独一个图案，卡片上用 */
export function glyph(kind: 'approval' | 'done') {
  const canvas = document.createElement('canvas')
  const g = prepare(canvas, WIDE * PITCH, 7 * PITCH)
  g.fillStyle = rgba(COLORS[kind], 1)
  GLYPHS[kind].forEach((line, r) => [...line].forEach((ch, c) => { if (ch === '#') g.fillRect(c * PITCH, r * PITCH, DOT, DOT) }))
  return canvas
}

export class Matrix {
  private state: State = 'off'
  private bars = 0
  private cols = 0
  private light = new Float32Array(0)
  private color: number[] = [...COLORS.off]
  private since = 0
  private bursts: { c: number; r: number; at: number }[] = []
  private pointer?: { c: number; r: number }
  private timer = 0
  private g!: CanvasRenderingContext2D

  constructor(private canvas: HTMLCanvasElement) {}

  /** bars：有几个会话在运行，画几根律动条 */
  set(state: State, bars: number) {
    if (state === this.state && bars === this.bars && this.since) return
    if (state !== this.state) this.since = performance.now()
    this.since ||= performance.now()
    this.state = state
    this.bars = bars
    this.wake()
  }

  resize(width: number) {
    const cols = Math.ceil(width / PITCH)
    if (cols === this.cols) return
    const old = this.light, had = this.cols
    this.cols = cols
    this.light = new Float32Array(cols * ROWS)
    for (let i = 0; i < old.length; i++) if (i % had < cols) this.light[Math.floor(i / had) * cols + (i % had)] = old[i]
    this.g = prepare(this.canvas, width, ROWS * PITCH)
    this.wake()
  }

  /** 从一点荡开一圈光；不给位置就从图案中心 */
  burst(x = (LEFT + WIDE / 2) * PITCH, y = (ROWS / 2) * PITCH) {
    this.bursts.push({ c: x / PITCH, r: y / PITCH, at: performance.now() })
    this.wake()
  }

  /** 鼠标附近的点会亮起来 */
  hover(x?: number, y = 0) {
    this.pointer = x === undefined ? undefined : { c: x / PITCH, r: y / PITCH }
    this.wake()
  }

  private wake() {
    clearTimeout(this.timer)
    if (this.cols) this.timer = setTimeout(() => this.tick(), 0)
  }

  private tick() {
    const now = performance.now(), age = (now - this.since) / 1000
    this.bursts = this.bursts.filter((b) => now - b.at < 1400)
    const lively = this.state === 'busy' || this.state === 'approval' || age < 2 || this.bursts.length > 0 || !!this.pointer
    this.draw(now, age, lively)
    // 没有动静时只剩光标在闪；画好的对勾连闪都不用
    if (lively) this.timer = setTimeout(() => this.tick(), FRAME)
    else if (this.state !== 'done') this.timer = setTimeout(() => this.tick(), BLINK)
  }

  private draw(now: number, age: number, lively: boolean) {
    const { g, cols, light } = this
    const t = now / 1000, target = COLORS[this.state]
    this.color = this.color.map((v, i) => (lively ? v + (target[i] - v) * 0.25 : target[i]))
    const hot = this.color.map((v) => v + (255 - v) * 0.45)
    g.clearRect(0, 0, cols * PITCH, ROWS * PITCH)
    for (let r = 0; r < ROWS; r++) {
      for (let c = 0; c < cols; c++) {
        const i = r * cols + c, want = Math.max(this.picture(c, r, t, age), this.ripple(c, r, t, now))
        light[i] = !lively ? want : want > light[i] ? light[i] + (want - light[i]) * 0.7 : Math.max(want, light[i] * 0.72 - 0.01)
        const v = light[i]
        g.fillStyle = v < 0.03 ? 'rgba(255,255,255,.045)' : rgba(v > 0.85 ? hot : this.color, Math.min(1, 0.05 + v))
        g.fillRect(c * PITCH, r * PITCH, DOT, DOT)
      }
    }
  }

  /** 状态图案 */
  private picture(c: number, r: number, t: number, age: number) {
    if (c < LEFT || c >= LEFT + WIDE || r < TOP || r >= TOP + 7) return 0
    switch (this.state) {
      case 'busy': return this.bar(c - LEFT, TOP + 6 - r, t)
      case 'idle': return lit(GLYPHS.idle, c, r) && (c < LEFT + 6 || (t * 1000) % (BLINK * 2) < BLINK) ? 0.9 : 0
      case 'approval': return lit(GLYPHS.approval, c, r) ? 0.8 + 0.2 * Math.sin(t * 7) : 0
      case 'done': return lit(GLYPHS.done, c, r) && c - LEFT < age * 24 ? 0.9 : 0 // 从左往右一笔画出来
      case 'off': return lit(GLYPHS.off, c, r) ? 0.75 : 0
    }
  }

  /** 律动条：不超过 4 个会话时每根两格宽，再多就一格宽，最多 6 根 */
  private bar(c: number, up: number, t: number) {
    const n = Math.min(this.bars, 6), w = n > 4 ? 1 : 2, k = Math.floor(c / (w + 1))
    if (k >= n || c % (w + 1) === w) return 0
    const h = 3.4 + 1.9 * Math.sin(t * (4.1 + k * 0.83) + k * 2.1) + 1.7 * Math.sin(t * (6.7 - k * 0.59) + k * 4.3)
    return up > h ? 0 : up > h - 1 ? 1 : 0.62
  }

  /** 图案以外的光：状态自带的波纹、荡开的圈、鼠标附近。文字压在上面，平时要够暗 */
  private ripple(c: number, r: number, t: number, now: number) {
    const d = Math.hypot(c - LEFT - WIDE / 2, r - ROWS / 2)
    let v = 0
    if (this.state === 'busy') v = 0.2 * Math.max(0, Math.sin(c * 0.21 - t * 2.6 + Math.sin(r * 0.55 + t * 1.3) * 1.2)) ** 3
    if (this.state === 'approval') v = 0.5 * Math.max(0, Math.sin(d * 0.42 - t * 6)) ** 4 * Math.max(0.25, 1 - d / 60)
    for (const b of this.bursts) {
      const s = (now - b.at) / 1400, gap = Math.abs(Math.hypot(c - b.c, r - b.r) - s * 130)
      if (gap < 5) v = Math.max(v, (1 - gap / 5) * (1 - s) * 0.95)
    }
    if (this.pointer) v = Math.max(v, 0.55 * (1 - Math.hypot(c - this.pointer.c, r - this.pointer.r) / 7))
    return v
  }
}
