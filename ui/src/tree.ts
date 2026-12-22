// 目录树里的一个节点，根节点就是工作台。展开时才读目录，展开着就跟着磁盘更新
import { el } from './label'
import type { DirWatch } from './watch'

export interface Entry { n: string; d: boolean; h: boolean }
/** 树要用到的外部操作 */
export interface TreeHost {
  watch: DirWatch
  list(path: string): Promise<Entry[]>
  /** 点了文件夹那一行，返回 true 表示已经处理，不用再展开或收起 */
  onPick(node: TreeNode): boolean
  onTerminal(path: string): void
  onFile(path: string): void
  onMenu(node: TreeNode, e: MouseEvent): void
}

export class TreeNode {
  readonly el = el('div')
  readonly row = el('div', 'row')
  private kids = el('div')
  private children: TreeNode[] = []
  private open = false
  private failed = false
  private seq = 0
  private reveal = ''
  private reload = () => void this.load()

  constructor(private host: TreeHost, readonly path: string, name: string, readonly dir: boolean, hidden = false, private depth = 0) {
    this.row.title = path
    this.row.style.setProperty('--depth', String(depth))
    this.row.classList.toggle('dim', hidden)
    const arrow = el('span', dir ? 'arrow' : 'arrow none')
    this.row.append(arrow, el('span', 'name', name))
    this.el.append(this.row, this.kids)
    // 不抢终端的焦点
    this.row.onmousedown = (e) => e.preventDefault()
    this.row.oncontextmenu = (e) => host.onMenu(this, e)
    if (!dir) {
      this.row.onclick = () => host.onFile(path)
      return
    }
    const term = Object.assign(el('button', 'act', '>_'), { title: '在这里开终端' })
    term.onclick = (e) => { e.stopPropagation(); host.onTerminal(path) }
    this.row.append(term)
    arrow.onclick = (e) => { e.stopPropagation(); this.toggle() }
    this.row.onclick = () => { if (!host.onPick(this)) this.toggle() }
  }

  toggle(open = !this.open) {
    if (open === this.open) return
    if (!open) this.pause()
    this.open = open
    this.row.classList.toggle('open', open)
    this.kids.hidden = !open
    if (open) this.resume()
  }

  /** 展开，在最上面插一行，比如新建时填名字的 */
  insert(row: HTMLElement) {
    this.toggle(true)
    row.style.setProperty('--depth', String(this.depth + 1))
    this.row.after(row) // 不放进 kids：磁盘一有变化那里会重排，输入框就丢了焦点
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
      const c = old.get(path)
      if (c?.dir !== e.d) return new TreeNode(this.host, path, e.n, e.d, e.h, this.depth + 1)
      old.delete(path)
      if (c.open && c.failed) this.host.watch.renew(path)
      return c
    })
    old.forEach((c) => c.pause())
    if (!entries.length) return this.note('空文件夹')
    const els = this.children.map((c) => c.el)
    if (els.length !== this.kids.children.length || els.some((x, i) => x !== this.kids.children[i])) this.kids.replaceChildren(...els)
    if (this.reveal) this.children.find((c) => c.path === this.reveal)?.row.scrollIntoView({ block: 'nearest' })
    this.reveal = ''
  }

  private note(text: string) {
    const n = el('div', 'note', text)
    n.style.setProperty('--depth', String(this.depth + 1))
    this.kids.replaceChildren(n)
  }
}
