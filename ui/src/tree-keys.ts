// 目录树里的 Ctrl+C / Ctrl+V / Ctrl+Z 和改名的 F2。键盘焦点一直在终端，所以按最后点的是哪里来分：
// 点中的那行亮着，这几个键就归它；点了别处或按了别的键就不亮了，按键还给终端、编辑框。
// 撤销归最后点的那台机器
import { command } from './platform.ts'
import type { TreeNode } from './tree'

const MODIFIERS = ['Control', 'Shift', 'Alt', 'Meta']

export interface TreeActions {
  copy(node: TreeNode): void
  paste(node: TreeNode): void
  rename(node: TreeNode): void
  undo(machine: string): void
  /** 点的地方属于哪台机器 */
  owner(at: Element): string
  /** 那台有没有可以撤销的 */
  undoable(machine: string): boolean
}

export class TreeKeys {
  private node?: TreeNode
  /** Ctrl+Z 现在归哪台机器，没有就是归终端 */
  private armed?: string
  private trees: HTMLElement
  private actions: TreeActions

  constructor(trees: HTMLElement, actions: TreeActions) {
    this.trees = trees
    this.actions = actions
    addEventListener('mousedown', (e) => this.press(e.target as Element), true)
    addEventListener('keydown', (e) => this.key(e), true)
  }

  /** 点中了一行 */
  select(node: TreeNode) {
    this.node?.row.classList.remove('selected')
    this.node = node
    node.row.classList.add('selected')
  }

  /** 刚做完一次新建、改名、粘贴或删除，不用再点一下目录树就能撤销 */
  arm(machine: string) { this.armed = machine }

  /** 按键还给终端、编辑框 */
  release() {
    this.node?.row.classList.remove('selected')
    this.node = undefined
    this.armed = undefined
  }

  private press(at: Element) {
    if (at.closest('.menu') || at.closest('dialog')) return // 右键菜单和问话的小窗都是对着那一行的，不算点了别处
    this.release()
    // 行上的按钮是去开终端、移除工作台，接着按的键不归目录树
    if (!this.trees.contains(at) || at.closest('button')) return
    const machine = this.actions.owner(at)
    if (this.actions.undoable(machine)) this.armed = machine
  }

  private key(e: KeyboardEvent) {
    if (MODIFIERS.includes(e.key)) return
    const typing = e.target instanceof HTMLInputElement
    // 目录树里正在填名字：按键归输入框，但不算点了别处
    if (typing && this.trees.contains(e.target as Node)) return this.arm(this.actions.owner(e.target as Element))
    const code = command(e) ? e.code : ''
    const { armed } = this, node = this.node?.row.isConnected ? this.node : undefined // 可能已经删了
    const run = (fn: () => void) => {
      e.preventDefault()
      e.stopImmediatePropagation()
      if (!e.repeat) fn()
    }
    if (node && code === 'KeyC') run(() => this.actions.copy(node))
    else if (node && code === 'KeyV') run(() => { this.arm(node.machine); this.actions.paste(node) }) // 没粘完就按 Ctrl+Z，也是撤这次粘贴
    else if (node?.parent && e.key === 'F2' && !(e.ctrlKey || e.shiftKey || e.altKey || e.metaKey)) run(() => this.actions.rename(node)) // 工作台那一行不能改
    // 撤完了还多按的也拦下，不然会把终端里的程序挂到后台。在别的输入框里打字，撤的是字
    else if (armed !== undefined && !typing && code === 'KeyZ') run(() => this.actions.undo(armed))
    else this.release()
  }
}
