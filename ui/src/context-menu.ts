// 右键菜单：在鼠标旁边列几个按钮，点了、点别处、按 Esc 或窗口失去焦点就收起。不抢终端的焦点
import { el } from './label'

export type MenuItem = [label: string, run: () => void]

export class ContextMenu {
  private el = el('div', 'menu')
  private target?: HTMLElement
  private opened?: AbortController

  /** target 是点的那一行，菜单开着时标出来 */
  open(items: MenuItem[], at: MouseEvent, target: HTMLElement) {
    this.close()
    this.el.replaceChildren(...items.map(([label, run]) => {
      const b = el('button', '', label)
      b.onclick = () => { this.close(); run() }
      return b
    }))
    this.el.onmousedown = (e) => e.preventDefault()
    this.el.oncontextmenu = (e) => e.preventDefault()
    document.body.append(this.el)
    // 靠近窗口边上时往回挪，不出界
    this.el.style.left = `${Math.max(0, Math.min(at.clientX, innerWidth - this.el.offsetWidth - 4))}px`
    this.el.style.top = `${Math.max(0, Math.min(at.clientY, innerHeight - this.el.offsetHeight - 4))}px`
    this.target = target
    target.classList.add('target')

    this.opened = new AbortController()
    const { signal } = this.opened, capture = true
    addEventListener('mousedown', (e) => { if (!this.el.contains(e.target as Node)) this.close() }, { signal, capture })
    addEventListener('wheel', () => this.close(), { signal, capture })
    addEventListener('blur', () => this.close(), { signal })
    addEventListener('keydown', (e) => {
      this.close()
      if (e.key !== 'Escape') return
      e.preventDefault() // 只收菜单，不能传给终端里的程序
      e.stopImmediatePropagation()
    }, { signal, capture })
  }

  private close() {
    this.opened?.abort()
    this.target?.classList.remove('target')
    this.el.remove()
  }
}
