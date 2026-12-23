// 一帧一帧地跑：step 说没动静了就停，要再动时叫醒它。停着的时候什么都不花
export class Loop {
  /** 两帧之间歇多少毫秒，0 是跟满屏幕。歇着时不占帧，终端来了字能马上画 */
  rest = 0
  private frame = 0
  private nap = 0
  private last = 0
  private called = false

  constructor(private step: (dt: number) => boolean) {}

  /** soon：正歇着也马上起来。不急的事等它歇完 */
  wake(soon = true) {
    this.called = true
    if (this.frame || (this.nap && !soon)) return
    if (!this.nap) this.last = performance.now()
    clearTimeout(this.nap)
    this.nap = 0
    this.frame = requestAnimationFrame(this.tick)
  }

  private tick = (now: number) => {
    const passed = now - this.last
    this.last = now
    this.called = false
    const more = this.step(Math.min(0.06, Math.max(0, passed) / 1000))
    this.frame = 0
    if (!more && !this.called) return
    if (!this.rest) this.frame = requestAnimationFrame(this.tick)
    else this.nap = window.setTimeout(() => { this.nap = 0; this.frame = requestAnimationFrame(this.tick) }, this.rest)
  }
}
