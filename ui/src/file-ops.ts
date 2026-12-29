// 目录树里能做的事：右键菜单，复制、粘贴、撤销、新建、改名、删除，拖进来、拖到别处。每样都对着那一行所在的机器做
import { Clipboard } from '@wailsio/runtime'
import type { Bridge } from './bridge'
import { ContextMenu, type MenuItem } from './context-menu'
import { ask, tell } from './dialog'
import { FileDrop } from './file-drop'
import type { Fleet } from './fleet'
import { base } from './label'
import { NameInput } from './name-input'
import { FILE_MANAGER, keyName } from './platform'
import { putInto } from './put'
import { RowDrag } from './row-drag'
import { quote, relative } from './shell-path'
import type { Station } from './station'
import type { TreeNode } from './tree'
import { TreeKeys } from './tree-keys'

/** 做不成就说一声 */
export const attempt = (p: Promise<unknown>) => void p.catch((e: Error) => tell('没有做成', e.message))

export class FileOps {
  readonly keys: TreeKeys
  /** 刚新建的，打开就能打字 */
  onCreated = (_s: Station, _path: string) => {}
  /** 改了名，或者撤销时放回去了 */
  onMoved = (_machine: string, _from: string, _to: string) => {}
  onWorkspace = async (_s: Station, _path: string) => {}
  private menu = new ContextMenu()
  private copying: Promise<unknown> = Promise.resolve()

  constructor(private bridge: Bridge, private fleet: Fleet, trees: HTMLElement, terms: HTMLElement) {
    /** 点的地方属于哪台；空白处算正在用的那台 */
    const owner = (at: Element) => at.closest<HTMLElement>('.station')?.dataset.machine ?? fleet.current.id
    this.keys = new TreeKeys(trees, {
      copy: (node) => attempt(this.copy(node)),
      paste: (node) => attempt(this.paste(node.dir ? node : node.parent!)), // 选中文件就粘贴到它旁边
      rename: (node) => this.rename(node),
      undo: (machine) => attempt(this.undo(machine)),
      owner,
      undoable: (machine) => !!fleet.get(machine)?.machine.undo,
    })
    const aim = {
      // 拖到空白处算放进当前工作台；拖到别的机器那一组的空白处，说不清要放哪，不收
      blank: (at: Element) => (at.closest('.machine-head') || owner(at) !== fleet.current.id ? undefined : fleet.current.sidebar.root),
      unfold: (at: Element) => { const s = fleet.get(owner(at)); if (s) fleet.fold(s, false) },
    }
    const drop = new FileDrop(trees, aim)
    bridge.on('dropped', ({ files }) => { const dir = drop.take(); if (dir) attempt(this.receive(dir, files)) })
    const look = (machine: string) => fleet.get(machine)?.machine.look ?? 0
    const drag = new RowDrag(trees, terms, {
      ...aim,
      name: (node) => ({ text: base(node.path), look: look(node.machine) }),
      // 填上相对路径，接着就能打字。别的机器上的路径，这个终端用不了
      terminal: (node) => { const s = fleet.current.sessions.active; return s && node.machine === fleet.current.id ? { text: quote(relative(s.cwd, node.path)), look: look(node.machine) } : undefined },
      folder: (node, dir, copy) => {
        const how = fleet.get(dir.machine)?.on && putInto({ machine: node.machine, path: node.path, dir: node.dir, root: !node.parent }, dir.machine, dir.path, copy)
        const where = node.machine === dir.machine ? '' : `${fleet.get(dir.machine)!.machine.label} 的 `
        return how ? { text: `${how === 'move' ? '移动' : '复制'}到 ${where}${base(dir.path)}`, look: look(dir.machine) } : undefined
      },
      insert: (node) => attempt(this.insert(node.path)),
      put: (node, dir, copy) => attempt(this.put(node, dir, copy)),
      lift: ({ machine, path, dir }, turn) => bridge.send('shell:lift', { at: machine, path, folder: dir, turn }),
      stop: () => bridge.send('shell:lift-stop'),
    })
    bridge.on('drag', (e) => drag.outside(e))
  }

  open(s: Station, node: TreeNode, root: boolean, e: MouseEvent) {
    const { path, dir } = node, far = s.machine.kind === 'SSH'
    this.menu.open([
      dir ? [['newFile', '新建文件', () => this.create(s, node, false)], ['newFolder', '新建文件夹', () => this.create(s, node, true)]] : [],
      [['copy', '复制', () => attempt(this.copy(node))], ['path', '复制路径', () => attempt(Clipboard.SetText(path))], ...(dir ? [['paste', '粘贴', () => attempt(this.paste(node))] as MenuItem] : [])],
      [
        ...(dir && !root ? [['workspace', '新开为工作台', () => attempt(this.onWorkspace(s, path))] as MenuItem] : []),
        ...(far ? [] : [['reveal', `在${FILE_MANAGER}中打开`, () => attempt(this.call(node, 'shell:reveal', { path, folder: dir }))] as MenuItem]), // 别的机器上的，这台电脑打不开
      ],
      root ? [] : [['rename', '重命名', () => this.rename(node)], ['trash', '删除', () => attempt(this.remove(node)), true]],
    ], e, node.row)
  }

  /** 组头上的菜单 */
  openHead(groups: MenuItem[][], e: MouseEvent, head: HTMLElement) { this.menu.open(groups, e, head) }

  private call<T>({ machine }: TreeNode, m: string, args: object) { return this.bridge.call<T>(m, { at: machine, ...args }, machine) }
  private copy(node: TreeNode) { return (this.copying = this.call(node, 'shell:copy', { path: node.path })) }

  private async paste(dir: TreeNode) {
    await this.copying.catch(() => {}) // 刚按完复制就粘贴，等它放进剪贴板
    const { parent } = dir
    const to = await this.call<string>(dir, 'shell:paste', { path: dir.path, beside: parent?.path ?? '' })
    ;(parent && to === parent.path ? parent : dir).refresh()
    this.keys.arm(dir.machine)
  }

  /** 从资源管理器拖进来的，复制到指着的文件夹里 */
  private async receive(dir: TreeNode, files: string[]) {
    this.landed(dir, await this.call<string[] | null>(dir, 'shell:drop', { path: dir.path, files }))
  }

  /** 目录树里的一行放进别的文件夹，可能是别的机器上的 */
  private async put(node: TreeNode, dir: TreeNode, copy: boolean) {
    const made = await this.call<string[] | null>(dir, 'shell:carry', { path: dir.path, from: node.machine, src: node.path, copy })
    this.landed(dir, made)
    if (made && !copy && node.machine === dir.machine) node.parent?.refresh()
  }

  /** 放好了，亮出来，马上能撤销。空的是用户中途不要了 */
  private landed(dir: TreeNode, made: string[] | null) {
    if (!made) return
    dir.refresh(made[0])
    this.keys.arm(dir.machine)
  }

  private async insert(path: string) {
    const { sessions } = this.fleet.current, s = sessions.active
    if (!s) return
    this.keys.release()
    s.view.term.focus()
    const [now] = await this.bridge.call<{ cwd?: string }[]>('info', { sids: [s.sid] }, this.fleet.current.id) // 记着的目录可能晚一两秒，现问一次
    if (sessions.list.includes(s)) s.view.term.paste(`${quote(relative(now?.cwd ?? s.cwd, path))} `)
  }

  private create(s: Station, dir: TreeNode, folder: boolean) {
    const naming = new NameInput(folder, '', async (name, entered) => {
      const path = await this.call<string>(dir, 'shell:create', { path: dir.path, name, folder })
      dir.refresh(path)
      this.keys.arm(dir.machine)
      if (entered && !folder) this.onCreated(s, path) // 点了别处的，不去抢
    }, () => this.fleet.focus())
    dir.insert(naming.el)
    naming.focus()
  }

  private rename(node: TreeNode) {
    const { machine, path } = node
    const naming = new NameInput(node.dir, base(path), (name) => node.rename(name, async () => {
      const to = await this.call<string>(node, 'shell:rename', { path, name })
      this.onMoved(machine, path, to)
      this.keys.arm(machine)
      return to
    }), () => this.fleet.focus())
    node.cover(naming.el)
    naming.focus()
  }

  private async undo(machine: string) {
    const back = await this.bridge.call<{ from: string; to: string }[] | null>('shell:undo', { at: machine }, machine)
    for (const { from, to } of back ?? []) this.onMoved(machine, from, to)
  }

  private async remove(node: TreeNode) {
    const { path, dir } = node, detail = '会先移到临时目录放 30 天，在左侧按 ' + keyName('Z') + ' 可以恢复。'
    if (!await ask({ title: `要删除「${base(path)}」${dir ? '和里面的所有内容' : ''}吗？`, detail, yes: '删除', danger: true })) return
    await this.call(node, 'shell:delete', { path })
    this.keys.arm(node.machine)
  }
}
