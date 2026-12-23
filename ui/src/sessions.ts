// 主窗口的会话和标签栏：开、关、切换，标签只列当前工作台的。标题、状态点由外壳推过来
import type { Bridge, SessionState } from './bridge'
import { ask } from './dialog'
import { label } from './label'
import type { TabStrip } from './tab-strip'
import { TerminalView } from './terminal'

export interface Session extends Omit<SessionState, 'card'> { view: TerminalView }
/** 刚打完字，这么快就来的输出是回显，不算动静 */
const ECHO_MS = 150

export class Sessions {
  readonly list: Session[] = []
  active?: Session
  /** 当前工作台；一个都没有时是空的 */
  workspace = ''
  /** 每个工作台上次看的是哪个会话 */
  private last = new Map<string, Session>()
  /** 每个工作台有几个终端正在开，免得来回切时重复开 */
  private opening = new Map<string, number>()
  onInput = (_s: Session, _data: string) => {}
  onActivate = (_s?: Session) => {}
  /** 终端出了多少字，回显不算 */
  onOutput = (_sid: number, _size: number) => {}
  private typed = { sid: 0, at: 0 }
  /** spawn 的回应和第一段输出谁先到不一定，先存着 */
  private early = new Map<number, string[]>()

  constructor(private bridge: Bridge, private tabs: TabStrip, private host: HTMLElement) {
    const on = (sid: number, fn: (s: Session) => void) => { const s = this.find(sid); if (s) fn(s) }
    tabs.onPick = (sid) => on(sid, (s) => this.activate(s))
    tabs.onClose = (sid) => on(sid, (s) => void this.close(s))
    tabs.onAdd = () => void this.openHere()
    bridge.on('data', ({ sid, d }) => {
      if (sid !== this.typed.sid || performance.now() - this.typed.at > ECHO_MS) this.onOutput(sid, d.length)
      const s = this.find(sid)
      if (s) s.view.term.write(d)
      else this.early.set(sid, [...(this.early.get(sid) ?? []), d])
    })
    bridge.on('exit', ({ sid }) => {
      this.early.delete(sid)
      const s = this.find(sid), focused = document.activeElement
      if (s) this.remove(s)
      // 正在别处打字（比如改文件）时，焦点不能跑到换上来的终端里
      if (focused instanceof HTMLElement && !this.host.contains(focused)) focused.focus()
    })
    // 标签留着等重连，但里面的程序都没了
    bridge.on('bridge-exit', () => this.list.forEach((s) => { s.agent = false }))
    bridge.on('state', ({ sessions }) => this.apply(sessions))
  }

  find(sid: number) { return this.list.find((s) => s.sid === sid) }

  /** 开一个终端并切过去。等的时候用户换了工作台，就不把他拉回来 */
  async open(cwd: string, ws = this.workspace): Promise<Session> {
    const s = await this.spawn(cwd, ws)
    if (ws === this.workspace) this.activate(s)
    else this.last.set(ws, s)
    return s
  }

  /** 在当前终端所在的目录再开一个 */
  openHere() { return this.open(this.active?.cwd ?? this.workspace) }

  /** 切到一个工作台，里面没有终端就在根目录开一个 */
  show(ws: string) {
    if (ws && !this.list.some((s) => s.ws === ws) && !this.opening.get(ws)) void this.openIn(ws, ws)
    else this.switchTo(ws)
  }

  /** 切到一个工作台，在指定目录开终端 */
  openIn(ws: string, dir: string) {
    this.workspace = ws
    const opened = this.open(dir, ws)
    this.switchTo(ws)
    return opened
  }

  /** 当前工作台没有终端，也没有正在开的 */
  get empty() { return !this.active && !this.opening.get(this.workspace) }

  private switchTo(ws: string) {
    this.workspace = ws
    this.select(this.last.get(ws) ?? this.visible[0])
  }

  /** 只留这些工作台的会话。被去掉的由外壳结束，这里只收掉界面 */
  keep(workspaces: string[]) {
    for (const s of this.list.filter((s) => !workspaces.includes(s.ws))) {
      this.drop(s)
      if (this.active === s) this.active = undefined
    }
  }

  private get visible() { return this.list.filter((s) => s.ws === this.workspace) }

  private async spawn(cwd: string, ws: string): Promise<Session> {
    this.opening.set(ws, (this.opening.get(ws) ?? 0) + 1)
    let s: Session | undefined
    const view = new TerminalView(this.host,
      (d) => {
        if (!s) return
        this.bridge.send('write', { sid: s.sid, d })
        if (!/[\r\n]/.test(d)) this.typed = { sid: s.sid, at: performance.now() }
        this.onInput(s, d)
      },
      (cols, rows) => { if (s) this.bridge.send('resize', { sid: s.sid, cols, rows }) })
    const { cols, rows } = view.term
    try {
      const r = await this.bridge.call<{ sid: number; cwd: string }>('spawn', { ws, cwd, cols, rows })
      s = { sid: r.sid, ws, cwd: r.cwd, fg: '', title: '', busy: false, agent: false, run: false, quiet: false, view }
    } catch (e) {
      view.dispose()
      this.opening.set(ws, this.opening.get(ws)! - 1)
      this.onActivate(this.active) // 没开成，外层要重新看看是不是空的
      throw e
    }
    this.opening.set(ws, this.opening.get(ws)! - 1)
    this.list.push(s)
    if (view.term.cols !== cols || view.term.rows !== rows) this.bridge.send('resize', { sid: s.sid, cols: view.term.cols, rows: view.term.rows })
    this.early.get(s.sid)?.forEach((d) => view.term.write(d))
    this.early.delete(s.sid)
    return s
  }

  activate(s: Session) {
    this.workspace = s.ws
    this.last.set(s.ws, s)
    this.select(s)
  }

  private select(s?: Session) {
    this.active = s
    this.list.forEach((x) => x.view.show(x === s))
    this.onActivate(s)
    this.render()
  }

  cycle(step: number) {
    const tabs = this.visible, n = tabs.length
    if (n && this.active) this.activate(tabs[(tabs.indexOf(this.active) + step + n) % n]!)
  }

  async close(s: Session) {
    if (s.busy && !await ask({ title: `「${label(s)}」还在运行，要关闭吗？`, detail: `${s.fg || '里面的程序'} 会一起结束。`, yes: '关闭终端' })) return
    if (!this.list.includes(s)) return // 问的时候它自己结束了
    this.bridge.send('kill', { sid: s.sid })
    this.remove(s)
  }

  /** WSL 重新连上后，在原来的目录里重开所有标签 */
  async reopen() {
    const old = this.list.splice(0), last = new Set(this.last.values())
    old.forEach((s) => s.view.dispose())
    this.active = undefined
    this.last.clear()
    this.early.clear()
    this.render()
    // 一起发出去，回应的先后和发出的一样，标签顺序不变
    await Promise.all(old.map(async (o) => {
      const s = await this.spawn(o.cwd, o.ws)
      if (!last.has(o)) this.render()
      else if (o.ws === this.workspace) this.activate(s)
      else this.last.set(o.ws, s)
    }))
  }

  render() { this.tabs.show(this.visible, this.active?.sid, !!this.workspace) }

  private remove(s: Session) {
    const i = this.visible.indexOf(s)
    this.drop(s)
    const next = this.visible[Math.min(i, this.visible.length - 1)]
    if (this.active !== s) this.render()
    else if (next) this.activate(next)
    else this.select()
  }

  private drop(s: Session) {
    this.list.splice(this.list.indexOf(s), 1)
    if (this.last.get(s.ws) === s) this.last.delete(s.ws)
    s.view.dispose()
  }

  private apply(states: SessionState[]) {
    for (const { sid, cwd, fg, title, busy, agent, run, quiet, alert } of states) {
      const s = this.find(sid)
      if (s) Object.assign(s, { cwd, fg, title, busy, agent, run, quiet, alert })
    }
    this.render()
  }
}
