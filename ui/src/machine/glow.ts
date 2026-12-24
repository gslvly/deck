// 一台机器的光：画出它的图形，要的话再从图形里抽出一根丝，沿着名字底下走。
// 在忙就流动；连着但没事是静的；正在连，一小段光沿着图形跑；断了就灭成灰的
import { ease } from '../light/spring'
import type { Rgb } from '../light/picture'
import type { Machine } from '../bridge'
import { drift, figureOf, hueOf, THREADS, trace } from './look'

export interface Showing { look: number; state: Machine['state']; busy: boolean }
/** 图形的中心和半径；丝从 y 那么高的地方走，到 end 为止 */
export interface Place { x: number; y: number; r: number; thread?: { y: number; end: number } }

const TAU = 2 * Math.PI, STEPS = 72
const GREY: Rgb = [0.42, 0.46, 0.53]
const near = (a: number, b: number) => Math.abs(a - b) < 0.004

export class Glow {
  private now: Showing = { look: 0, state: 'on', busy: false }
  private tint: Rgb = GREY
  private shade: Rgb = GREY
  /** 有多少是亮着的；流得多快；丝伸出去多少；刚连上时闪的那一下 */
  private lit = 0
  private flow = 0
  private reach = 0
  private flash = 0
  private phase = 1.1
  private lap = 0
  private hover = false
  private fresh = true

  /** 返回要不要重画 */
  show(next: Showing) {
    const { now } = this
    if (!this.fresh && now.look === next.look && now.state === next.state && now.busy === next.busy) return false
    if (!this.fresh && now.state !== 'on' && next.state === 'on') { this.flash = 1; this.reach = 0 }
    this.now = next
    if (this.fresh) { // 一打开就是这样的，不用从灰的亮起来
      this.fresh = false
      this.lit = this.reach = next.state === 'on' ? 1 : 0
      this.blend(1)
    }
    return true
  }

  /** 鼠标在上面，轻轻动起来 */
  touch(on: boolean) { this.hover = on }

  step(dt: number) {
    const { state, busy } = this.now, on = state === 'on', flow = !on ? 0 : busy ? 1 : this.hover ? 0.7 : 0
    this.lit = ease(this.lit, on ? 1 : 0, dt, 0.25)
    this.flow = ease(this.flow, flow, dt, flow > this.flow ? 0.2 : 0.8)
    this.reach = ease(this.reach, on ? 1 : 0, dt, on ? 0.35 : 0.15)
    this.flash = ease(this.flash, 0, dt, 0.5)
    this.phase = (this.phase + dt * 1.9 * this.flow) % (TAU * 5) // 花要转五分之一圈才对得上
    this.lap = (this.lap + dt / 1.5) % 1
    this.blend(1 - Math.exp(-dt / 0.2))
    return state === 'joining' || this.flow > 0.01 || flow > 0 || this.flash > 0.01 || !near(this.lit, on ? 1 : 0) || !near(this.reach, on ? 1 : 0)
  }

  private blend(k: number) {
    const { tint, shade } = hueOf(this.now.look), grey = this.now.state === 'off'
    const to = (from: Rgb, goal: Rgb): Rgb => [from[0] + (goal[0] - from[0]) * k, from[1] + (goal[1] - from[1]) * k, from[2] + (goal[2] - from[2]) * k]
    this.tint = to(this.tint, grey ? GREY : tint)
    this.shade = to(this.shade, grey ? GREY : shade)
  }

  draw(c: CanvasRenderingContext2D, { x, y, r, thread }: Place) {
    const figure = figureOf(this.now.look), { lit, flash, now } = this
    const ink = c.createLinearGradient(x - r, y - r, x + r, y + r)
    ink.addColorStop(0.1, css(this.tint))
    ink.addColorStop(0.95, css(this.shade))
    c.strokeStyle = ink
    c.lineCap = c.lineJoin = 'round'
    c.globalCompositeOperation = 'lighter'
    const paths = Array.from({ length: THREADS[figure]! }, (_, n) => this.path(figure, n, x, y, r, 0, 1))
    if (thread && this.reach > 0.01) this.runOut(c, figure, x, y + r * 0.86, r, thread)
    c.strokeStyle = ink
    const wide = Math.max(1.05, r / 11), base = now.state === 'off' ? 0.62 : now.state === 'paused' ? 0.5 : 0.3
    for (const [n, path] of paths.entries()) {
      const front = n === 0 ? 1 : 0.62
      stroke(c, path, wide * 7, (0.04 + 0.03 * this.flow + 0.16 * flash) * lit) // 光晕，外面一层更淡
      stroke(c, path, wide * 3.4, (0.1 + 0.05 * this.flow + 0.2 * flash) * lit)
      stroke(c, path, wide, front * (base + (1 - base) * lit))
    }
    if (now.state === 'joining') for (let n = 0; n < paths.length; n++) {
      const at = (this.lap + n / paths.length) % 1, run = this.path(figure, n, x, y, r, at, at + 0.3)
      stroke(c, run, wide * 4, 0.16)
      stroke(c, run, wide * 1.15, 1)
    }
    if (flash > 0.01) { // 刚连上：一圈光散开
      const ring = new Path2D()
      ring.arc(x, y, r * (1 + 1.1 * (1 - flash)), 0, TAU)
      stroke(c, ring, 1.2, flash * 0.6)
    }
    c.globalAlpha = 1
    c.globalCompositeOperation = 'source-over'
  }

  private path(figure: number, n: number, x: number, y: number, r: number, from: number, to: number) {
    const p = new Path2D(), closed = figure !== 2 && figure !== 4, steps = Math.ceil(STEPS * (to - from))
    let pen = false, last = 0
    for (let i = 0; i <= steps; i++) {
      const u = from + ((to - from) * i) / steps, t = u > 1 ? u - 1 : u, { x: dx, y: dy } = trace(figure, n, t, this.phase, this.flow)
      if (!closed && t < last) pen = false // 不是一圈的，跑到头从另一头再来
      if (pen) p.lineTo(x + dx * r, y + dy * r)
      else p.moveTo(x + dx * r, y + dy * r)
      pen = true
      last = t
    }
    return p
  }

  /** 名字底下那两根丝：从图形的下沿（from 那么高）弯过来，远了就淡掉 */
  private runOut(c: CanvasRenderingContext2D, figure: number, x: number, from: number, r: number, { y, end }: { y: number; end: number }) {
    const start = x, far = start + (end - start) * this.reach, swing = 0.12 + 0.88 * this.flow
    const fade = c.createLinearGradient(start, 0, end, 0)
    fade.addColorStop(0, css(this.tint, 0.15))
    fade.addColorStop(Math.min(0.5, r / (end - start)), css(this.tint, 0.95))
    fade.addColorStop(0.55, css(this.shade, 0.6))
    fade.addColorStop(1, css(this.shade, 0))
    c.strokeStyle = fade
    for (const n of [0, 1]) {
      const p = new Path2D()
      for (let at = start; at <= far; at += 2) {
        const open = Math.min(1, (at - start) / 40), turn = Math.exp(-(((at - start) / 13) ** 2)), h = y + (from - y) * turn + drift(figure, n, at - start, this.phase) * swing * open
        if (at === start) p.moveTo(at, h)
        else p.lineTo(at, h)
      }
      stroke(c, p, 4.5, 0.05 + 0.09 * this.flow + 0.3 * this.flash)
      stroke(c, p, 1, (n ? 0.4 : 0.62) + 0.25 * this.flow)
    }
  }
}

const css = ([r, g, b]: Rgb, a = 1) => `rgb(${(r * 255).toFixed(0)} ${(g * 255).toFixed(0)} ${(b * 255).toFixed(0)} / ${a})`
function stroke(c: CanvasRenderingContext2D, path: Path2D, width: number, alpha: number) {
  if (alpha <= 0.004) return
  c.globalAlpha = Math.min(1, alpha)
  c.lineWidth = width
  c.stroke(path)
}
