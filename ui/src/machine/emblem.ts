// 徽记：一小块画布，画着一台机器的光。给了 thread 就占一整行，光丝从名字底下过去
import { el } from '../label'
import { Loop } from '../light/loop'
import { Glow, type Place, type Showing } from './glow'

/** 小东西慢慢流着，三十帧就够顺；没在用这个窗口时再省一半 */
const GENTLE = 30, AWAY = 66

class Painting {
  readonly el = el('canvas', 'emblem')
  private glow = new Glow()
  private drawn = ''
  private loop = new Loop((dt) => this.tick(dt))

  constructor(private size: () => { w: number; h: number }, private place: (w: number, h: number) => Place) {
    this.el.ariaHidden = 'true'
  }

  show(s: Showing) { if (this.glow.show(s) || !this.drawn) this.wake() }
  touch(on: boolean) { this.glow.touch(on); this.wake() }
  /** 大小变了，或者从藏着的地方又露出来 */
  wake() { this.loop.wake() }

  private tick(dt: number) {
    const { w, h } = this.size(), dpr = devicePixelRatio
    if (!this.el.isConnected || !w || !h) { this.drawn = ''; return false } // 看不见就不画，露出来时再叫醒
    const moving = this.glow.step(dt), key = `${w} ${h} ${dpr}`, c = this.el.getContext('2d')!
    if (this.drawn !== key) {
      this.drawn = key
      this.el.width = Math.round(w * dpr)
      this.el.height = Math.round(h * dpr)
      this.el.style.width = `${w}px`
      this.el.style.height = `${h}px`
    }
    c.setTransform(dpr, 0, 0, dpr, 0, 0)
    c.clearRect(0, 0, w, h)
    this.glow.draw(c, this.place(w, h))
    this.loop.rest = document.hasFocus() ? GENTLE : AWAY
    return moving
  }
}

/** 单独一个徽记，px 是边长。四周留一点给光晕 */
export class Emblem {
  private painting: Painting
  readonly el: HTMLCanvasElement
  constructor(px = 24) {
    const size = { w: px, h: px }
    this.painting = new Painting(() => size, () => ({ x: px / 2, y: px / 2, r: px / 2 - Math.max(2, px / 9) }))
    this.el = this.painting.el
  }
  show(s: Showing) { this.painting.show(s) }
  touch(on: boolean) { this.painting.touch(on) }
  dispose() { this.el.remove() }
}

/** 铺满 host 的一整行：左边是徽记，光丝贴着下沿走到右边 */
export class Banner {
  private painting: Painting
  private watch: ResizeObserver
  constructor(host: HTMLElement, at: { x: number; r: number }) {
    this.painting = new Painting(() => ({ w: host.clientWidth, h: host.clientHeight }), (w, h) => ({ x: at.x, y: h / 2 - 1, r: at.r, thread: { y: h - 6, end: w - 10 } }))
    host.prepend(this.painting.el)
    host.addEventListener('pointerenter', () => this.painting.touch(true))
    host.addEventListener('pointerleave', () => this.painting.touch(false))
    this.watch = new ResizeObserver(() => this.painting.wake())
    this.watch.observe(host)
  }
  show(s: Showing) { this.painting.show(s) }
  dispose() { this.watch.disconnect(); this.painting.el.remove() }
}
