// 拖目录树里的一行：放进别的文件夹、放进终端，或者拖到窗口外面去。
// 用指针事件，不用浏览器自带的拖放：那样按下时终端会丢焦点。鼠标到了别的窗口上，由外壳换成系统的拖放，回来再接着
import type { DragNews } from './bridge'
import { FolderAim, type AimActions } from './folder-aim'
import { el } from './label'
import { setLook } from './machine/look'
import { MAC } from './platform'
import { TreeNode } from './tree'

export interface Hint { /** 跟着鼠标显示的字 */ text: string; /** 哪台机器的颜色 */ look: number }
export interface RowDragActions extends AimActions {
  /** 指着终端时会填进去什么，不能填就没有 */
  terminal(node: TreeNode): Hint | undefined
  /** 指着文件夹时会怎样，不能放就没有 */
  folder(node: TreeNode, dir: TreeNode, copy: boolean): Hint | undefined
  /** 哪儿都没指着时显示的 */
  name(node: TreeNode): Hint
  insert(node: TreeNode): void
  put(node: TreeNode, dir: TreeNode, copy: boolean): void
  /** 开始拖了，turn 是第几次；页面这边放下了，或者不拖了 */
  lift(node: TreeNode, turn: number): void
  stop(): void
}

export class RowDrag {
  private from?: { node: TreeNode; x: number; y: number }
  private tip?: HTMLElement
  private aim: FolderAim
  private last?: { x: number; y: number; copy: boolean }
  private drop?: () => void
  /** 现在听谁的：page 是页面自己的指针事件；out 是出了窗口，归系统管；shell 是回来了但还在系统手里，鼠标在哪由外壳说 */
  private by: 'page' | 'out' | 'shell' = 'page'
  /** 第几次拖。上一次在外面的可能还没完，它的消息不能算到这次头上 */
  private turn = 0
  /** 拖过就不算点击，免得松手时又打开文件 */
  private dragged = false

  constructor(private trees: HTMLElement, private terms: HTMLElement, private actions: RowDragActions) {
    this.aim = new FolderAim(trees, actions, () => this.look())
    trees.addEventListener('pointerdown', (e) => this.press(e))
    trees.addEventListener('click', (e) => { if (this.dragged) e.stopPropagation() }, true)
    addEventListener('pointermove', (e) => this.move(e), true)
    addEventListener('pointerup', () => this.release(), true)
    addEventListener('pointercancel', () => { if (this.by === 'page') this.end() }, true)
    addEventListener('blur', () => { if (this.by === 'page') this.end() })
    for (const type of ['keydown', 'keyup'] as const) addEventListener(type, (e) => this.key(e), true)
  }

  /** 外壳说往外拖到哪一步了，见 DragNews */
  outside({ turn, state, x, y, copy }: DragNews) {
    if (!this.from || !this.tip || turn !== this.turn) return
    if (state === 'end') return this.end(false)
    this.by = state === 'out' ? 'out' : state === 'back' ? 'page' : 'shell'
    if (state === 'back') return
    this.tip.hidden = state === 'out'
    if (state === 'out') return this.point()
    this.last = { x, y, copy }
    this.look()
    if (state !== 'drop') return
    const { drop } = this
    this.end(false)
    drop?.()
  }

  private press(e: PointerEvent) {
    this.end()
    this.turn++
    this.dragged = false
    const at = e.target as Element, node = TreeNode.at(at)
    if (e.button === 0 && node?.row.contains(at) && !at.closest('button')) this.from = { node, x: e.clientX, y: e.clientY }
  }

  private move(e: PointerEvent) {
    if (!this.from || this.by !== 'page') return // 刚出窗口时还会来几条迟到的
    if (!(e.buttons & 1)) return this.end() // 在窗口外面松的手
    const { node, x, y } = this.from
    if (!this.tip) {
      if (Math.hypot(e.clientX - x, e.clientY - y) < 5) return // 手抖一下仍然是点击
      this.dragged = true
      this.tip = el('div', 'drag-tip')
      document.body.append(this.tip)
      document.body.classList.add('dragging')
      this.actions.lift(node, this.turn)
    }
    this.tip.hidden = false
    this.hold(e.pointerId)
    this.last = { x: e.clientX, y: e.clientY, copy: MAC ? e.altKey : e.ctrlKey }
    this.look()
  }

  /** 抓住鼠标：终端里的程序不该收到移动。从外面回来以后要重新抓 */
  private hold(pointer: number) {
    if (this.trees.hasPointerCapture(pointer)) return
    try { this.trees.setPointerCapture(pointer) } catch { /* 刚好松手了 */ }
  }

  /** 看看指着哪，放下会怎样 */
  private look() {
    const { from, last, tip } = this
    if (!from || !last || !tip || this.by === 'out') return
    const at = document.elementFromPoint(last.x, last.y), { node } = from, { copy } = last
    let hint: Hint | undefined, dir: TreeNode | undefined
    this.drop = undefined
    const inTerm = !!at && this.terms.contains(at), inTrees = !!at && this.trees.contains(at)
    if (inTerm && (hint = this.actions.terminal(node))) this.drop = () => this.actions.insert(node)
    if (inTrees) {
      const under = dir = this.aim.find(at)
      hint = under && this.actions.folder(node, under, copy)
      if (hint) this.drop = () => this.actions.put(node, under!, copy)
      else dir = undefined
    }
    this.point(inTrees ? at : undefined, dir, inTerm && !!hint)
    const { text, look } = hint ?? this.actions.name(node)
    tip.textContent = text
    setLook(tip, look)
    tip.style.left = `${Math.min(last.x + 14, innerWidth - tip.offsetWidth - 6)}px`
    tip.style.top = `${Math.min(last.y + 16, innerHeight - tip.offsetHeight - 6)}px`
  }

  /** 标出会放在哪 */
  private point(at?: Element, dir?: TreeNode, terminal = false) {
    if (at) this.aim.point(at, this.last!.y, dir)
    else this.aim.clear()
    this.terms.classList.toggle('dropping', terminal)
    document.body.classList.toggle('can-drop', terminal || !!dir)
  }

  private key(e: KeyboardEvent) {
    if (!this.tip) return
    if (e.type === 'keydown' && e.key === 'Escape') {
      e.preventDefault()
      e.stopImmediatePropagation()
      return this.end()
    }
    if (e.key !== (MAC ? 'Alt' : 'Control') || !this.last) return
    this.last.copy = e.type === 'keydown'
    this.look()
  }

  private release() {
    const { drop } = this
    if (this.by !== 'page') return
    this.end()
    setTimeout(() => { this.dragged = false }) // 点击事件紧跟在松手后面
    drop?.()
  }

  /** tell：外壳还不知道，告诉它不用跟了 */
  private end(tell = true) {
    if (this.tip && tell) this.actions.stop()
    this.from = this.last = this.drop = undefined
    this.by = 'page'
    this.tip?.remove()
    this.tip = undefined
    this.point()
    document.body.classList.remove('dragging')
  }
}
