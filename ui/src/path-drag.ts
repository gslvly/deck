// 把目录树里的一行拖进终端。用指针事件，不用浏览器自带的拖放：那样按下时终端会丢焦点
import { el } from './label'
import { TreeNode } from './tree'

export interface PathDragActions {
  /** 跟着鼠标显示的字，也就是会填进去的；没有终端可放时是空的 */
  label(node: TreeNode): string
  drop(node: TreeNode): void
}

export class PathDrag {
  private from?: { node: TreeNode; x: number; y: number }
  private tip?: HTMLElement
  private over = false
  /** 拖过就不算点击，免得松手时又打开文件 */
  private dragged = false

  constructor(private trees: HTMLElement, private terms: HTMLElement, private actions: PathDragActions) {
    trees.addEventListener('pointerdown', (e) => this.press(e))
    trees.addEventListener('click', (e) => { if (this.dragged) e.stopPropagation() }, true)
    addEventListener('pointermove', (e) => this.move(e), true)
    addEventListener('pointerup', () => this.release(), true)
    addEventListener('pointercancel', () => this.end(), true)
    addEventListener('blur', () => this.end())
    addEventListener('keydown', (e) => {
      if (!this.tip || e.key !== 'Escape') return
      e.preventDefault()
      e.stopImmediatePropagation()
      this.end()
    }, true)
  }

  private press(e: PointerEvent) {
    this.end()
    this.dragged = false
    const at = e.target as Element, node = TreeNode.at(at)
    if (e.button === 0 && node?.row.contains(at) && !at.closest('button')) this.from = { node, x: e.clientX, y: e.clientY }
  }

  private move(e: PointerEvent) {
    if (!this.from) return
    if (!(e.buttons & 1)) return this.end() // 在窗口外面松的手
    const { node, x, y } = this.from
    if (!this.tip) {
      if (Math.hypot(e.clientX - x, e.clientY - y) < 5) return // 手抖一下仍然是点击
      const label = this.actions.label(node)
      if (!label) return
      this.dragged = true
      this.trees.setPointerCapture(e.pointerId) // 终端里的程序不该收到鼠标移动
      this.tip = el('div', 'drag-tip', label)
      document.body.append(this.tip)
      document.body.classList.add('dragging')
    }
    const box = this.terms.getBoundingClientRect()
    this.over = e.clientX >= box.left && e.clientX < box.right && e.clientY >= box.top && e.clientY < box.bottom
    this.terms.classList.toggle('dropping', this.over)
    document.body.classList.toggle('can-drop', this.over)
    this.tip.style.left = `${Math.min(e.clientX + 14, innerWidth - this.tip.offsetWidth - 6)}px`
    this.tip.style.top = `${Math.min(e.clientY + 16, innerHeight - this.tip.offsetHeight - 6)}px`
  }

  private release() {
    const node = this.over ? this.from?.node : undefined
    this.end()
    setTimeout(() => { this.dragged = false }) // 点击事件紧跟在松手后面
    if (node) this.actions.drop(node)
  }

  private end() {
    this.from = undefined
    this.over = false
    this.tip?.remove()
    this.tip = undefined
    this.terms.classList.remove('dropping')
    document.body.classList.remove('dragging', 'can-drop')
  }
}
