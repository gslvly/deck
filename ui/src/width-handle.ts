// 右侧栏左边那条可以拖的线
import { el } from './label'

export class WidthHandle {
  readonly el = el('div', 'handle')

  constructor(private target: HTMLElement, onDone: (width: number) => void) {
    this.el.onpointerdown = (e) => {
      e.preventDefault()
      this.el.setPointerCapture(e.pointerId)
      const { width: was } = target.getBoundingClientRect() // 按挪了多少算：把手不正好在边线上，一抓不能跳
      this.el.onpointermove = (m) => this.set(Math.max(1, was + e.clientX - m.clientX))
      this.el.onlostpointercapture = () => {
        this.el.onpointermove = this.el.onlostpointercapture = null
        const { width } = target.getBoundingClientRect() // 太宽太窄的由 CSS 拦住
        this.set(width)
        onDone(Math.round(width))
      }
    }
  }

  set(width: number) { if (width) this.target.style.setProperty('--width', `${width}px`) }
}
