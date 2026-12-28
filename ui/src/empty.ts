// 没有终端时的样子：同一根光丝，放大了在屏幕中间绕一圈，下面一句话和一个按钮。鼠标能拨它
import { icon, type IconName } from './icons'
import { el } from './label'
import { Loop } from './light/loop'
import { LAP, type Picture } from './light/picture'
import { Spring } from './light/spring'
import { Stage } from './light/stage'
import { Weave } from './light/weave'

const RADIUS = 54
/** 没人碰它，流这么多秒就静下来 */
const AWAKE = 25

export class EmptyScreen {
  private text: HTMLElement
  private button = el('button', 'key')
  private stage?: Stage
  private weave = new Weave()
  /** 正在用的那台机器的外观 */
  look = 0
  private bend = new Spring(0, 15, 0.14)
  private bendAt = 0
  private reach = 0
  private time = 0
  private awake = AWAKE
  private loop = new Loop((dt) => this.tick(dt))

  constructor(private host: HTMLElement, onAction: () => void) {
    this.text = host.querySelector('p')!
    this.text.after(this.button)
    this.button.onclick = onAction
    host.onpointermove = (e) => {
      const r = host.getBoundingClientRect(), off = e.clientY - r.top - this.level(r.height)
      this.bendAt = e.clientX - r.left
      this.bend.target = Math.abs(off) < 120 ? off * 0.8 : 0
      this.wake()
    }
    host.onpointerleave = () => { this.bend.target = 0 }
  }

  /** action 是按钮上的字，没有就不给按钮 */
  show(text: string, action = '', image: IconName = 'add') {
    this.text.textContent = text
    if (action && this.button.textContent !== action) this.button.replaceChildren(icon(image), action)
    this.button.hidden = !action
    if (!this.host.hidden) return
    this.host.hidden = false
    this.reach = 0
    try {
      this.stage ??= new Stage(this.host.querySelector('canvas')!, 30)
      this.stage.onBack = () => this.wake()
    } catch (e) {
      return console.warn('空着的屏幕不带光', e)
    }
    this.wake()
  }

  hide() {
    if (this.host.hidden) return
    this.host.hidden = true
    this.stage?.resize(1, 1, 1) // 把显存还回去
  }

  private wake() {
    this.awake = AWAKE
    if (this.stage) this.loop.wake()
  }

  private level(height: number) { return height / 2 - 22 }

  private tick(dt: number) {
    const w = this.host.clientWidth, h = this.host.clientHeight
    if (this.host.hidden || !this.stage) return false
    this.loop.rest = document.hasFocus() ? 0 : 30
    this.awake -= dt
    this.weave.sync([1, 2, 3].map((id) => ({ id, kind: 'busy', quiet: this.awake <= 0, look: this.look })))
    this.time = (this.time + dt) % LAP
    this.reach = Math.min(this.reach + dt * 1900, 1e5)
    for (const id of [1, 2, 3]) this.weave.feed(id, 6) // 轻轻地摆
    const moving = [this.bend.step(dt), this.weave.step(dt * 0.6)].includes(true)
    this.stage.resize(w, h, devicePixelRatio)
    this.stage.draw(this.picture(w, h))
    return moving
  }

  private picture(w: number, h: number): Picture {
    const x = w / 2, level = this.level(h), from = x + RADIUS * 0.6
    return {
      time: this.time, mark: { x, y: level - RADIUS, r: RADIUS }, level, road: { text: x, from, to: from, end: w + 120, fade: 200 },
      sway: { size: 4.6, length: 2.4, left: 0.8 }, strands: this.weave.strands, reach: this.reach - x - 2 * Math.PI * RADIUS, pluck: { x: this.bendAt, by: this.bend.value, width: 110 },
    }
  }
}
