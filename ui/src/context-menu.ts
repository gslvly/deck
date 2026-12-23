// 右键菜单：在鼠标旁边列几个按钮，点了、点别处、按 Esc 或窗口失去焦点就收起。不抢终端的焦点
import { icon, type IconName } from './icons'
import { el } from './label'

/** danger：删东西的，标成红色 */
export type MenuItem = [icon: IconName, label: string, run: () => void, danger?: boolean]

export class ContextMenu {
  private el = el('div', 'menu')
  private target?: HTMLElement
  private opened?: AbortController

  /** 一组一组用线隔开；target 是点的那一行，菜单开着时标出来 */
  open(groups: MenuItem[][], at: MouseEvent, target: HTMLElement) {
    this.close()
    this.el.replaceChildren(...groups.filter((g) => g.length).flatMap((group, i) => [...(i ? [el('hr')] : []), ...group.map((item) => this.button(item))]))
    this.el.onmousedown = (e) => e.preventDefault()
    this.el.oncontextmenu = (e) => e.preventDefault()
    document.body.append(this.el)
    // 靠近窗口边上时往回挪，不出界。从鼠标尖那里展开
    const x = Math.max(0, Math.min(at.clientX, innerWidth - this.el.offsetWidth - 6)), y = Math.max(0, Math.min(at.clientY, innerHeight - this.el.offsetHeight - 6))
    this.el.style.left = `${x}px`
    this.el.style.top = `${y}px`
    this.el.style.transformOrigin = `${at.clientX - x}px ${at.clientY - y}px`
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

  private button([name, label, run, danger]: MenuItem) {
    const b = el('button', danger ? 'danger' : '')
    b.append(icon(name), el('span', '', label))
    b.onclick = () => { this.close(); run() }
    return b
  }

  private close() {
    this.opened?.abort()
    this.target?.classList.remove('target')
    this.el.remove()
  }
}
