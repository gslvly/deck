// 标题栏：一个会话一束光丝，从左边进来绕一圈，贴着状态文字底下过去，穿过标签，在右边散开。
// 空着的地方拖动窗口、双击最大化；鼠标碰到光丝会把它拨开，松开还会颤几下
import { Window } from '@wailsio/runtime'
import { Loop } from './light/loop'
import { LAP, type Pane, type Picture, type Rgb } from './light/picture'
import { ease, Spring } from './light/spring'
import { Stage } from './light/stage'
import { type Thread, threadsOf, tints, Weave } from './light/weave'
import { turn } from './lamp'
import { MAC } from './platform'
import { Sign } from './sign'
import type { Summary } from './summary'
import type { TabInfo, TabStrip } from './tab-strip'
import { WindowButtons } from './window-buttons'

/** 光比标题栏多出来一截，盖住下面那块屏的上沿 */
const SPILL = 20
/** 圈的位置和大小。Mac 上左边让给系统的三个按钮，和 top.css 里的 .mac 对着 */
const MARK = { x: MAC ? 104 : 26, r: 11.5 }
/** 一笔画过去每秒多少像素 */
const PACE = 1500
/** 只是慢慢流着，或者没在用这个窗口时，一秒三十帧就够顺了；有东西在滑、正拨着它，才跟满屏幕 */
const GENTLE = 30
const NONE: Rgb = [0.55, 0.62, 0.74]

export class TitleBar {
  private stage?: Stage
  /** 现在画得了光。画不了时标签照样要滑、要滚 */
  private lit = false
  private words: Sign
  private weave = new Weave()
  private buttons = new WindowButtons()
  private threads = new Map<number, Thread>()
  private glow = new Map<number, number>()
  private textEnd = new Spring(0, 16)
  private bend = new Spring(0, 26, 0.12)
  private bendAt = 0
  private lensOn = new Spring(0, 14)
  private lensTint: Rgb = NONE
  /** 有好几台机器时，没在忙的地方用正在用的那台的颜色 */
  private rest: Rgb = NONE
  private lensPower = 0
  private reach = 0
  private booting = true
  private time = 0
  private loop = new Loop((dt) => this.tick(dt))
  /** 标题栏的宽高、按钮占多宽、下面那块屏从哪到哪。大小变了才量，不在每一帧里量 */
  private size = { w: 0, h: 0, buttons: 0, left: 0, right: 0 }

  constructor(private el: HTMLElement, sign: HTMLElement, private tabs: TabStrip, private below: HTMLElement) {
    this.words = new Sign(sign)
    el.append(this.buttons.el)
    try {
      this.stage = new Stage(el.querySelector('canvas')!)
      this.stage.onLost = () => this.light(false)
      this.stage.onBack = () => this.light(true)
      this.lit = true
    } catch (e) {
      console.warn('标题栏改用不带光的样子', e)
      this.light(false)
    }
    tabs.onChange = () => this.wake()
    const sizes = new ResizeObserver(() => this.measure())
    sizes.observe(el)
    sizes.observe(below)
    el.addEventListener('mousedown', (e) => e.preventDefault()) // 不抢终端的焦点
    el.addEventListener('dblclick', (e) => { if (this.blank(e)) void Window.ToggleMaximise() })
    el.addEventListener('pointermove', (e) => this.touch(e))
    el.addEventListener('pointerleave', () => this.release())
    this.weave.sync([{ id: 0, kind: 'busy' }])
    this.wake()
  }

  /** sessions 是各台机器上的，合在一起画 */
  /** look 是正在用的那台的外观，只有一台机器时不给 */
  show({ text, state }: Summary, sessions: TabInfo[], look?: number) {
    this.words.show(text)
    this.textEnd.target = this.words.right
    this.booting = state === 'boot'
    const threads = threadsOf(sessions)
    this.threads = new Map(threads.map((t) => [t.id, t]))
    if (this.booting) this.weave.sync([{ id: 0, kind: 'busy' }])
    else this.weave.sync(threads, state === 'off' ? 'off' : 'idle', look)
    this.rest = look === undefined ? NONE : tints({ id: 0, kind: 'idle', look })[0] // 别的机器在忙，光丝照样有
    this.wake()
  }

  /** 终端刚出了多少字，光丝跟着动 */
  feed(sid: number, size: number) {
    this.weave.feed(sid, size)
    this.loop.wake(false)
  }

  /** 从头再画一笔 */
  sweep() { this.reach = 0; this.wake() }

  private measure() {
    const { el, below } = this
    this.size = { w: el.clientWidth, h: el.clientHeight, buttons: this.buttons.el.offsetWidth, left: below.offsetLeft, right: below.offsetLeft + below.offsetWidth }
    this.wake()
  }

  private light(on: boolean) {
    this.lit = on
    this.el.classList.toggle('flat', !on)
    this.wake()
  }

  private wake() { this.loop.wake() }

  private tick(dt: number) {
    const { w, h } = this.size, turning = turn()
    if (!this.lit) {
      const sliding = this.tabs.step(dt)
      this.loop.rest = sliding ? 0 : GENTLE
      return sliding || turning
    }
    this.time = (this.time + dt) % LAP
    // 每样都要走一步，不能前面的动了后面的就不算
    const flowing = this.weave.step(dt), moving = [this.tabs.step(dt), this.textEnd.step(dt), this.bend.step(dt), this.lensOn.step(dt), this.shine(dt), this.draw(dt)].includes(true)
    this.stage!.resize(w, h + SPILL, devicePixelRatio)
    this.stage!.draw(this.picture())
    this.loop.rest = document.hasFocus() && (moving || this.bend.value) ? 0 : GENTLE
    return moving || flowing || turning
  }

  /** 一笔画到哪了：连上之前只绕圈，连上以后一路画到头 */
  private draw(dt: number) {
    const end = this.booting ? 14 : this.size.w + 200
    if (this.reach >= end) return false
    this.reach = Math.min(end, this.reach + dt * PACE)
    return true
  }

  /** 每张标签里透出来的光，慢慢亮、慢慢灭 */
  private shine(dt: number) {
    const { tabs, lens } = this.tabs.picture
    let moving = false
    const toward = (now: number, target: number) => { const next = ease(now, target, dt, 0.2); moving ||= Math.abs(target - next) > 0.004; return next }
    for (const id of this.glow.keys()) if (!tabs.some((t) => t.sid === id)) this.glow.delete(id)
    for (const { sid } of tabs) this.glow.set(sid, toward(this.glow.get(sid) ?? 0, this.threads.has(sid) ? 1 : 0))
    this.lensOn.target = lens ? 1 : 0
    const thread = lens && this.threads.get(lens.sid), to = thread ? tints(thread)[0] : this.rest
    this.lensPower = toward(this.lensPower, thread ? 1 : 0.2)
    this.lensTint = [toward(this.lensTint[0], to[0]), toward(this.lensTint[1], to[1]), toward(this.lensTint[2], to[2])]
    return moving
  }

  private picture(): Picture {
    const { tray, tabs, lens, view } = this.tabs.picture, { w, h, buttons, left, right } = this.size, y = h / 2, text = this.textEnd.value
    const pane = (t: { sid: number; box: Pane['box'] }): Pane => { const thread = this.threads.get(t.sid); return { box: t.box, tint: thread ? tints(thread)[0] : this.rest, power: this.glow.get(t.sid) ?? 0 } }
    return {
      time: this.time, mark: { x: MARK.x, y: y - 1, r: MARK.r }, level: y, reach: this.reach - MARK.x - 2 * Math.PI * MARK.r,
      road: { text, from: tray?.x ?? text + 90, to: tray ? tray.x + tray.w : text + 90, end: w - buttons - 10 },
      strands: this.weave.strands, tray, view, tabs: tabs.map(pane),
      lens: lens && { box: lens.box, tint: this.lensTint, power: this.lensPower, on: this.lensOn.value },
      floor: { left, right, y: h }, pluck: { x: this.bendAt, by: this.bend.value, width: 46 },
    }
  }

  /** 鼠标在空的地方：离光丝越近，把它拨得越弯 */
  private touch(e: PointerEvent) {
    const { tray } = this.tabs.picture
    if (!this.blank(e) || e.clientX < (tray ? tray.x + tray.w : 160) + 30) return this.release()
    const off = e.clientY - this.size.h / 2
    this.bendAt = e.clientX
    this.bend.jump(off * 0.75)
    this.wake()
  }

  private release() {
    if (!this.bend.target && !this.bend.value) return
    this.bend.target = 0
    this.wake()
  }

  private blank(e: Event) { return !(e.target as Element).closest('#tabs, button') }
}
