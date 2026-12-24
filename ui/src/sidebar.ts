// 侧栏「文件夹」模式里的一台机器：每个工作台一棵目录树。只管显示和报告点击
import type { SessionState } from './bridge'
import { iconButton } from './icons'
import { base, el, parentHint, urgent } from './label'
import { TreeNode, type Entry } from './tree'
import type { DirWatch } from './watch'

interface Item { tree: TreeNode; dot: HTMLElement; hint: HTMLElement }

export class Sidebar {
  /** root：点的是工作台那一行，不是它里面的文件夹 */
  onSwitch = (_ws: string, _root: boolean) => {}
  onTerminal = (_ws: string, _dir: string) => {}
  onFile = (_path: string) => {}
  onRemove = (_ws: string) => {}
  onMenu = (_node: TreeNode, _root: boolean, _e: MouseEvent) => {}
  onSelect = (_node: TreeNode) => {}
  private items = new Map<string, Item>()
  private current = ''

  constructor(private host: HTMLElement, private machine: string, private watch: DirWatch, private list: (path: string) => Promise<Entry[]>) {}

  set(paths: string[]) {
    for (const [path, { tree }] of this.items) {
      if (paths.includes(path)) continue
      tree.pause()
      tree.el.remove()
      this.items.delete(path)
    }
    for (const path of paths) {
      if (this.items.has(path)) continue
      const item = this.create(path)
      this.items.set(path, item)
      this.host.append(item.tree.el)
    }
    for (const [path, { hint }] of this.items) hint.textContent = parentHint(path, paths)
  }

  expand(ws: string) { this.items.get(ws)?.tree.toggle(true) }

  /** 当前工作台那一行 */
  get root() { return this.items.get(this.current)?.tree }

  /** 把当前工作台滚到看得见的地方 */
  reveal() { this.items.get(this.current)?.tree.row.scrollIntoView({ block: 'nearest' }) }

  /** 标出当前工作台，和每个工作台里要处理的事。没在用这台时 current 是空的 */
  mark(current: string, sessions: Pick<SessionState, 'ws' | 'alert' | 'run' | 'quiet'>[]) {
    for (const [path, { tree, dot }] of this.items) {
      const kind = urgent(sessions.filter((s) => s.ws === path))
      dot.className = `dot ${kind}`
      dot.hidden = !kind
      tree.row.classList.toggle('current', path === current)
    }
    const moved = current !== this.current
    this.current = current
    if (moved) this.reveal()
  }

  private create(path: string): Item {
    const tree = new TreeNode({
      machine: this.machine,
      watch: this.watch,
      list: this.list,
      onTerminal: (dir) => this.onTerminal(path, dir),
      onFile: (file) => this.onFile(file),
      onMenu: (node, e) => this.onMenu(node, node.path === path, e),
      onSelect: (node) => this.onSelect(node),
      onPick: (node) => {
        if (path === this.current) return false
        this.onSwitch(path, node.path === path)
        node.toggle(true)
        return true
      },
    }, path, base(path), true)
    tree.el.classList.add('workspace')
    const dot = el('span'), hint = el('span', 'hint')
    const x = iconButton('close', '移除工作台，不删文件', { className: 'act' })
    x.onclick = (e) => { e.stopPropagation(); this.onRemove(path) }
    tree.row.querySelector('.name')!.after(hint, dot)
    tree.row.append(x)
    return { tree, dot, hint }
  }
}
