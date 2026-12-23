// 入口面板变大变小时平滑过去：外框从现在的样子展开或收起，里面的卡片跟着挪。窗口是固定的画布，见 dock_windows.go
export interface Size { w: number; h: number }
export const UNFOLD_MS = 380
const timing = { duration: UNFOLD_MS, easing: 'cubic-bezier(.3, .1, .1, 1)' }

/** 一张卡片：离面板底边多远，这一趟要从差多少的地方挪过来 */
interface Place { lift: number; by: number }

export class Unfold {
  private panel: HTMLElement
  private inside: () => HTMLElement[]
  private show: (visible: Size, moving: boolean) => void
  private from: Size = { w: 0, h: 0 }
  private to: Size = { w: 0, h: 0 }
  private places = new Map<HTMLElement, Place>()
  private run?: Animation
  private others: Animation[] = []
  private timer: ReturnType<typeof setTimeout> | undefined

  /** inside 是要跟着挪的那些；show 报告窗口要露出多大一块，展开前先放大，收完了再缩小 */
  constructor(panel: HTMLElement, inside: () => HTMLElement[], show: (visible: Size, moving: boolean) => void) {
    this.panel = panel
    this.inside = inside
    this.show = show
  }

  /** 内容变了：量出该多大，从现在的样子过去。大小没变就接着走，不从头来 */
  fit() {
    const at = this.run ? Number(this.run.currentTime ?? 0) : UNFOLD_MS
    const done = this.run?.effect?.getComputedTiming().progress ?? 1
    this.stop() // 不停下来量到的是半路上的大小
    const r = this.panel.getBoundingClientRect(), h = Math.ceil(r.height), to = { w: h && Math.ceil(r.width), h }
    const lifts = new Map(this.inside().map((el) => [el, this.panel.offsetHeight - el.offsetTop - el.offsetHeight]))
    const same = to.w === this.to.w && to.h === this.to.h && [...lifts].every(([el, lift]) => (this.places.get(el)?.lift ?? lift) === lift)
    const now = { w: this.from.w + (this.to.w - this.from.w) * done, h: this.from.h + (this.to.h - this.from.h) * done }
    this.places = new Map([...lifts].map(([el, lift]) => {
      const old = this.places.get(el)
      return [el, { lift, by: !old ? 0 : same ? old.by : lift - old.lift + old.by * (1 - done) }]
    }))
    if (!same) this.from = now
    this.to = to
    if (same && at >= UNFOLD_MS) return
    if (!this.from.h || !to.h) { this.from = to; this.show(to, false); return } // 从没有到有、整个收起来，不用展开
    this.start(same ? at : 0)
  }

  private start(at: number) {
    const { from, to } = this, px = (s: Size) => ({ width: `${s.w}px`, height: `${s.h}px` })
    this.show({ w: Math.ceil(Math.max(from.w, to.w)), h: Math.ceil(Math.max(from.h, to.h)) }, true)
    this.panel.classList.add('moving')
    this.run = this.panel.animate([px(from), px(to)], timing)
    this.others = [...this.places].filter(([, p]) => p.by).map(([el, p]) => el.animate([{ translate: `0 ${p.by}px` }, { translate: '0 0' }], timing))
    for (const a of [this.run, ...this.others]) a.currentTime = at
    // 用计时器而不是等动画结束：窗口被挡住时动画会停
    this.timer = setTimeout(() => { this.stop(); this.from = to; this.show(to, false) }, UNFOLD_MS - at)
  }

  private stop() {
    clearTimeout(this.timer)
    this.run?.cancel()
    this.others.forEach((a) => a.cancel())
    this.run = undefined
    this.others = []
    this.panel.classList.remove('moving')
  }
}
