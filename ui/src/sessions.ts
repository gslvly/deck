// 主窗口的会话和标签栏：开、关、切换，标签只列当前工作台的。标题、状态点由外壳推过来
import type { Bridge, Missed, SessionState } from './bridge'
import { ask } from './dialog'
import { label } from './label'
import { Inbox, type Kept, rejoin } from './rejoin'
import type { TabStrip } from './tab-strip'
import { TerminalView } from './terminal'

export interface Session extends Omit<SessionState, 'card'> { view: TerminalView }
/** 刚打完字，这么快就来的输出是回显，不算动静 */
const ECHO_MS = 150
/** 要在新的 bridge 上重开的终端；front 是它那个工作台里正看着的 */
interface Owed { cwd: string; ws: string; front: boolean }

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
  /** spawn 的回应和第一段输出谁先到不一定；接回时也要先补上错过的。没轮到的都在这里存着 */
  private inbox = new Inbox()
  /** 第几次连接。又断了，前一次没接完的就不管了 */
  private round = 0
  private owed: Owed[] = []

  constructor(private bridge: Bridge, private tabs: TabStrip, private host: HTMLElement) {
    const on = (sid: number, fn: (s: Session) => void) => { const s = this.find(sid); if (s) fn(s) }
    tabs.onPick = (sid) => on(sid, (s) => this.activate(s))
    tabs.onClose = (sid) => on(sid, (s) => void this.close(s))
    tabs.onAdd = () => void this.openHere()
    bridge.on('data', ({ sid, d, at }) => {
      if (sid !== this.typed.sid || performance.now() - this.typed.at > ECHO_MS) this.onOutput(sid, d.length)
      if (this.inbox.take(sid, d, at)) this.find(sid)?.view.term.write(d)
    })
    bridge.on('exit', ({ sid }) => {
      this.inbox.drop(sid)
      on(sid, (s) => this.ended(s))
    })
    // 标签留着等重连。终端没留在那头的，里面的程序都没了
    bridge.on('bridge-exit', ({ kept }) => {
      this.round++
      if (!kept) this.list.forEach((s) => { s.agent = false })
    })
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
    this.owed = this.owed.filter((o) => workspaces.includes(o.ws))
    for (const s of this.list.filter((s) => !workspaces.includes(s.ws))) {
      this.drop(s)
      if (this.active === s) this.active = undefined
    }
  }

  private get visible() { return this.list.filter((s) => s.ws === this.workspace) }

  private async spawn(cwd: string, ws: string): Promise<Session> {
    this.opening.set(ws, (this.opening.get(ws) ?? 0) + 1)
    let s: Session | undefined
    const view = this.view(() => s)
    const { cols, rows } = view.term
    try {
      const r = await this.bridge.call<{ sid: number; cwd: string }>('spawn', { ws, cwd, cols, rows })
      s = blank({ sid: r.sid, ws, cwd: r.cwd }, view)
    } catch (e) {
      view.dispose()
      this.opening.set(ws, this.opening.get(ws)! - 1)
      this.onActivate(this.active) // 没开成，外层要重新看看是不是空的
      throw e
    }
    this.opening.set(ws, this.opening.get(ws)! - 1)
    this.list.push(s)
    if (view.term.cols !== cols || view.term.rows !== rows) this.resize(s)
    this.inbox.open(s.sid).forEach((d) => view.term.write(d))
    return s
  }

  /** 建一个终端的界面。知道是哪个会话之前，who 返回空 */
  private view(who: () => Session | undefined) {
    return new TerminalView(this.host,
      (d) => {
        const s = who()
        if (!s) return
        this.bridge.send('write', { sid: s.sid, d })
        if (!/[\r\n]/.test(d)) this.typed = { sid: s.sid, at: performance.now() }
        this.onInput(s, d)
      },
      () => { const s = who(); if (s) this.resize(s) })
  }

  private resize({ sid, view: { term } }: Session) { this.bridge.send('resize', { sid, cols: term.cols, rows: term.rows }) }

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

  /** 重新连上，终端还在那头跑着：没了的收掉，其余的接回来，补上错过的输出 */
  async adopt(kept: Kept[]) {
    const round = ++this.round, { gone, all } = rejoin(this.list.map((s) => s.sid), kept)
    for (const s of this.list.filter((s) => gone.includes(s.sid))) this.ended(s)
    for (const k of all) {
      if (this.find(k.sid)) continue
      let s: Session | undefined
      const view = this.view(() => s) // 建的时候就会量一次大小，那时还没有 s
      this.list.push(s = blank(k, view))
      const paid = this.owed.findIndex((o) => o.ws === k.ws && o.cwd === k.cwd) // 其实开成了，只是没等到回应就断了
      if (paid >= 0) this.owed.splice(paid, 1)
    }
    this.list.sort((a, b) => a.sid - b.sid)
    if (!this.active && this.workspace) this.switchTo(this.workspace)
    else this.render()
    await Promise.all(this.list.map((s) => this.attach(s, round)))
    if (round === this.round) await this.repay()
  }

  private async attach(s: Session, round: number) {
    const stale = () => round !== this.round || !this.list.includes(s)
    let missed: Missed
    try {
      missed = await this.bridge.call<Missed>('attach', { sid: s.sid, at: this.inbox.hold(s.sid) })
    } catch {
      if (!stale()) this.ended(s) // 刚好结束了
      return
    }
    if (stale()) return
    void s.view.replay(missed).then(() => this.resize(s)) // 断线时窗口可能改过大小
    this.inbox.open(s.sid, missed.at).forEach((d) => s.view.term.write(d))
  }

  /** 重新连上，原来的终端都没了：在原来的目录里重开所有标签 */
  async reopen() {
    const old = this.list.splice(0), last = new Set(this.last.values())
    this.owed.push(...old.map((o) => ({ cwd: o.cwd, ws: o.ws, front: last.has(o) })))
    old.forEach((s) => s.view.dispose())
    this.inbox = new Inbox() // 编号会从头来，以前存着的不能混进去
    this.active = undefined
    this.last.clear()
    this.render()
    await this.repay()
  }

  /** 开到一半又断了的，留到下次连上再开 */
  private async repay() {
    // 一起发出去，回应的先后和发出的一样，标签顺序不变
    const round = this.round
    await Promise.all(this.owed.map(async (o) => {
      const s = await this.spawn(o.cwd, o.ws).catch(() => undefined)
      if (s || round === this.round) this.owed = this.owed.filter((x) => x !== o)
      if (!s) return
      if (!o.front) this.render()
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

  /** 自己结束的，不是用户关的。正在别处打字（比如改文件）时，焦点不能跑到换上来的终端里 */
  private ended(s: Session) {
    const focused = document.activeElement
    this.remove(s)
    if (focused instanceof HTMLElement && !this.host.contains(focused)) focused.focus()
  }

  private drop(s: Session) {
    this.inbox.drop(s.sid)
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

const blank = ({ sid, ws, cwd }: Kept, view: TerminalView): Session => ({ sid, ws, cwd, fg: '', title: '', busy: false, agent: false, run: false, quiet: false, view })
