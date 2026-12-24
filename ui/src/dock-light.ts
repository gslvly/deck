// 右下角入口那一小条上的光：和标题栏同一根光丝，绕一圈，贴着字底下过去。只管画
import { Loop } from './light/loop'
import { LAP, type Picture } from './light/picture'
import { ease, Spring } from './light/spring'
import { Stage } from './light/stage'
import { turn } from './lamp'
import { type Thread, Weave } from './light/weave'

export const MARK = { x: 23, y: 20, r: 10 }

export class DockLight {
  private stage?: Stage
  private weave = new Weave()
  private bend = new Spring(0, 24, 0.13)
  private bendAt = 0
  private end = 0
  private time = 0
  private flash = 0
  private room = 0
  private loop = new Loop((dt) => this.tick(dt))

  /** right 说字到哪儿为止 */
  constructor(private bar: HTMLElement, private right: () => number) {
    this.loop.rest = 40 // 它一直露在桌面上，又小，动得省一点
    try {
      this.stage = new Stage(bar.querySelector('canvas')!, 10)
      this.stage.onBack = () => this.wake()
    } catch (e) {
      console.warn('入口不带光', e)
    }
  }

  show(threads: Thread[], connected: boolean, look?: number) {
    this.weave.sync(threads, connected ? 'idle' : 'off', look)
    this.wake()
  }

  /** 鼠标在上面：把线拨弯；离开就弹回去 */
  touch(x?: number, y = 0) {
    if (x === undefined) this.bend.target = 0
    else { this.bendAt = x; this.bend.jump((y - this.bar.clientHeight / 2) * 0.6) }
    this.wake()
  }

  /** 有东西飞进来，亮一下 */
  glow() { this.flash = 1; this.wake() }

  /** 小条正变宽或变窄到这么宽：画布先按宽的备好，不用每帧重建；变的时候跟满屏幕刷新 */
  stretch(room: number, moving: boolean) {
    this.room = room
    this.loop.rest = moving ? 0 : 40
    this.wake()
  }

  wake() { this.loop.wake() }

  private tick(dt: number) {
    const w = this.bar.clientWidth, h = this.bar.clientHeight
    if (!w) return false
    const turning = turn()
    if (!this.stage) return turning
    this.time = (this.time + dt) % LAP
    this.flash = ease(this.flash, 0, dt, 0.35)
    this.end = this.end ? ease(this.end, w, dt, 0.09) : w
    for (const { kind, id, quiet } of this.weave.kinds) if (kind === 'busy' && !quiet) this.weave.feed(id, 12) // 这一页收不到终端输出，只知道有没有，给个平常的动静
    const moving = [turning, this.weave.step(dt), this.bend.step(dt), this.flash > 0.01, Math.abs(this.end - w) > 0.3]
    this.stage.resize(Math.max(w, this.room), h, devicePixelRatio)
    this.stage.draw(this.picture(h))
    return moving.includes(true)
  }

  private picture(h: number): Picture {
    const text = this.right(), { end, flash } = this, room = Math.max(24, end - text)
    return {
      time: this.time, mark: MARK, level: h / 2, reach: 1e5, road: { text, from: text + Math.min(60, room * 0.8), to: text + Math.min(60, room * 0.8), end: end + 14, fade: Math.min(150, room) },
      sway: { size: 1, length: 0.8, left: 0 }, strands: this.weave.strands.map((s) => ({ ...s, presence: s.presence * (1 + flash * 2.4), energy: s.energy + flash * 0.5 })),
      pluck: { x: this.bendAt, by: this.bend.value, width: 34 },
    }
  }
}
