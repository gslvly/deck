// 目录树里的一个节点，根节点就是工作台。展开时才读目录，展开着就跟着磁盘更新
import { fileIcon, folderIcon } from './file-icons'
import { iconButton } from './icons'
import { arrange, base, el } from './label'
import { scatter } from './light/dust'
import type { DirWatch } from './watch'

/** h：名字以点开头；i：被 git 忽略 */
export interface Entry { n: string; d: boolean; h: boolean; i: boolean }
/** 树要用到的外部操作 */
export interface TreeHost {
  /** 在哪台机器上 */
  machine: string
  watch: DirWatch
  list(path: string): Promise<Entry[]>
  /** 点了文件夹那一行，返回 true 表示已经处理，不用再展开或收起 */
  onPick(node: TreeNode): boolean
  onTerminal(path: string): void
  onFile(path: string): void
  onMenu(node: TreeNode, e: MouseEvent): void
  /** 鼠标在这一行按下，左右键都算；按在行里的按钮上不算 */
  onSelect(node: TreeNode): void
}

export class TreeNode {
  private static nodes = new WeakMap<Element, TreeNode>()
  /** 页面上的一处属于哪个节点：在某一行上就是那一行，在展开的内容里就是那个文件夹 */
  static at(e: Element | null): TreeNode | undefined {
    for (; e; e = e.parentElement) if (this.nodes.has(e)) return this.nodes.get(e)
    return undefined
  }

  readonly el: HTMLElement
  readonly row = el('div', 'row')
  /** 文件夹的图标也是开关：点它只展开、收起，不切工作台 */
  readonly icon: SVGSVGElement
  private kids = el('div', 'kids')
  private children: TreeNode[] = []
  private open = false
  private failed = false
  /** 改了名的：新名字 → 原来那个。新的那一行出来时照着它展开 */
  private twins = new Map<string, TreeNode>()
  private seq = 0
  private reveal = ''
  private reload = () => void this.load()
  private depth: number

  constructor(private host: TreeHost, readonly path: string, name: string, readonly dir: boolean, readonly parent?: TreeNode) {
    this.depth = parent ? parent.depth + 1 : 0
    this.el = el('div', dir ? 'node' : 'node file')
    this.el.style.setProperty('--depth', String(this.depth))
    this.row.title = path
    this.icon = dir ? folderIcon() : fileIcon(name)
    this.row.append(this.icon, el('span', 'name', name))
    this.el.append(this.row, ...(dir ? [this.kids] : []))
    TreeNode.nodes.set(this.el, this)
    // 不抢终端的焦点
    this.row.onmousedown = (e) => {
      e.preventDefault()
      if (!(e.target as Element).closest('button')) host.onSelect(this)
    }
    this.row.oncontextmenu = (e) => host.onMenu(this, e)
    if (!dir) {
      this.row.onclick = () => host.onFile(path)
      return
    }
    const term = iconButton('terminal', '在这里开终端', { className: 'act' })
    term.onclick = (e) => { e.stopPropagation(); host.onTerminal(path) }
    this.row.append(term)
    this.icon.onclick = (e) => { e.stopPropagation(); this.toggle() }
    this.row.onclick = () => { if (!host.onPick(this)) this.toggle() }
  }

  get machine() { return this.host.machine }

  toggle(open = !this.open) {
    if (open === this.open) return
    if (!open) this.pause()
    this.open = open
    this.row.classList.toggle('open', open)
    this.unfold()
    if (open) this.resume()
  }

  /** 展开，在最上面插一行，比如新建时填名字的 */
  insert(row: HTMLElement) {
    this.toggle(true)
    row.classList.add('node')
    row.style.setProperty('--depth', String(this.depth + 1))
    this.row.after(row) // 不放进 kids：磁盘一有变化那里会重排，输入框就丢了焦点
  }

  /** 在原地盖上一行，比如改名时填名字的；拿掉以后，原来的又露出来 */
  cover(row: HTMLElement) {
    row.classList.add('over')
    this.row.before(row)
  }

  /** 改名，run 去真的改，返回新路径。磁盘变化的通知可能先到，所以改之前就记下 */
  async rename(name: string, run: () => Promise<string>) {
    const { twins } = this.parent!
    twins.set(name, this)
    try {
      const path = await run()
      this.row.querySelector('.name')!.textContent = name // 重新读到之前，别又露出老名字
      this.parent!.refresh(path)
    } catch (e) {
      twins.delete(name)
      throw e
    }
  }

  /** 展开并重新读一遍：/mnt 下的变化不一定有通知。reveal 是读到后要滚到看得见的那个 */
  refresh(reveal = '') {
    this.reveal = reveal
    if (this.open) this.reload()
    else this.toggle(true)
  }

  /** 收起或移除后不再盯磁盘；里面展开过的记着，再打开时还是原样 */
  pause() {
    if (!this.open) return
    this.seq++
    this.host.watch.remove(this.path, this.reload)
    this.children.forEach((c) => c.pause())
  }

  private resume() {
    if (!this.open) return
    this.host.watch.add(this.path, this.reload) // 先盯着再读，中间的变化不会漏
    this.reload()
    this.children.forEach((c) => c.resume())
  }

  /** 有东西可看才展开，第一次展开时要等读到了 */
  private unfold() { this.kids.classList.toggle('out', this.open && !!this.kids.firstChild) }

  private async load() {
    const seq = ++this.seq
    try {
      const entries = await this.host.list(this.path)
      if (seq === this.seq) this.show(entries)
    } catch (e) {
      if (seq !== this.seq) return
      this.failed = true
      this.children.splice(0).forEach((c) => c.pause())
      this.note(`打不开：${(e as Error).message}`)
    }
  }

  private show(entries: Entry[]) {
    this.failed = false
    const old = new Map(this.children.map((c) => [c.path, c]))
    this.children = entries.map((e) => {
      const path = `${this.path.replace(/\/$/, '')}/${e.n}`
      let c = old.get(path)
      if (c?.dir === e.d) {
        old.delete(path)
        if (c.open && c.failed) this.host.watch.renew(path)
      } else {
        c = new TreeNode(this.host, path, e.n, e.d, this)
        const twin = this.twins.get(e.n)
        this.twins.delete(e.n)
        if (twin?.dir === e.d) {
          old.delete(twin.path)
          twin.pause() // 先放开老路径，再盯新的：在那头是同一个目录
          c.like(twin)
        }
      }
      c.row.classList.toggle('dotted', e.h)
      c.row.classList.toggle('ignored', !!e.i) // 服务器上常驻的旧 bridge 不报这个
      return c
    })
    old.forEach((c) => c.pause())
    if (old.size <= 3) for (const c of old.values()) if (c.row.offsetParent) void scatter(c.row.querySelector('.name')!) // 删掉一两个时化成光点，一大批的不用
    if (!entries.length) return this.note('空文件夹')
    arrange(this.kids, this.children.map((c) => c.el))
    this.unfold()
    if (this.reveal) this.children.find((c) => c.path === this.reveal)?.row.scrollIntoView({ block: 'nearest' })
    this.reveal = ''
  }

  /** 和改名前一样：展开过的还展开着，里面的读到了再照着来 */
  private like(twin: TreeNode) {
    for (const c of twin.children) this.twins.set(base(c.path), c)
    if (twin.open) this.toggle(true)
  }

  private note(text: string) {
    const n = el('div', 'note', text)
    n.style.setProperty('--depth', String(this.depth + 1))
    this.kids.replaceChildren(n)
    this.unfold()
  }
}
