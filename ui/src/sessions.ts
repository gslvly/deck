// 一台机器的会话和标签：开、关、切换，标签只列当前工作台的。标题、状态点由外壳推过来。
// 每台一份，标签条和终端屏是共用的，只有你正在用的那台（front）往上放东西
import type { Missed, SessionState } from './bridge'
import { ask } from './dialog'
import { label, SECRETARY } from './label'
import type { Line } from './line'
import { type Inbox, type Kept, rejoin } from './rejoin'
import type { TabStrip } from './tab-strip'
import { TerminalView } from './terminal'

export interface Session extends Omit<SessionState, 'card' | 'at'> { view: TerminalView }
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
  /** 切到秘书，它还没开着 */
  onSecretary = () => {}
  private front = false
  private typed = { sid: 0, at: 0 }
  /** 用来认出这台的那段编号 */
  private known?: number
  /** 第几次连接。又断了，前一次没接完的就不管了 */
  private round = 0
  private owed: Owed[] = []
  private line: Pick<Line, 'call' | 'send'>
  private inbox: Inbox
  private tabs: Pick<TabStrip, 'show'>
  private host: HTMLElement

  /** inbox 各台共用。spawn 的回应和第一段输出谁先到不一定；接回时也要先补上错过的。没轮到的都在那里存着 */
  constructor(line: Pick<Line, 'call' | 'send'>, inbox: Inbox, tabs: Pick<TabStrip, 'show'>, host: HTMLElement) {
    this.line = line
    this.inbox = inbox
    this.tabs = tabs
    this.host = host
  }

  /** 断开了。标签留着等重连；终端没留在那头的（kept 不是真），里面的程序都没了 */
  lost(kept?: boolean) {
    this.round++
    if (!kept) this.list.forEach((s) => { s.agent = false })
  }

  /** 你切到这台来了，或者走了。来了以后再调 show、activate 或 resume，说清楚看哪个 */
  face(front: boolean) {
    this.front = front
    if (!front) this.list.forEach((s) => s.view.show(false))
  }

  /** 回到上次看的那个 */
  resume() { this.select(this.active) }

  /** 刚打完字，马上来的输出是回显 */
  echoing(sid: number) { return sid === this.typed.sid && performance.now() - this.typed.at <= ECHO_MS }

  /** 终端自己结束了 */
  exited(sid: number) { const s = this.find(sid); if (s) this.ended(s) }

  /** 这台从窗口里去掉了。终端还在那头跑，这里只收掉界面 */
  dispose() {
    this.round++
    this.owed = []
    this.active = undefined
    this.list.splice(0).forEach((s) => s.view.dispose())
    if (this.known !== undefined) this.inbox.forget(this.known)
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
  openHere() { if (this.workspace === SECRETARY) return; return this.open(this.active?.cwd ?? this.workspace) }

  /** 切到一个工作台，里面没有终端就在根目录开一个 */
  show(ws: string) {
    if (ws === SECRETARY) {
      this.switchTo(ws)
      if (!this.active) this.onSecretary()
    } else if (ws && !this.list.some((s) => s.ws === ws) && !this.opening.get(ws)) void this.openIn(ws, ws)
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
    for (const s of this.list.filter((s) => s.role !== 'secretary' && !workspaces.includes(s.ws))) {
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
      const r = await this.line.call<{ sid: number; cwd: string }>('spawn', { ws, cwd, cols, rows })
      s = blank({ sid: r.sid, ws, cwd: r.cwd }, view)
      this.known = r.sid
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

  /** 外壳自己开的：秘书、工人。只加上标签，不把人拉过去；正等着秘书的话就切给他看 */
  join(k: Kept) {
    if (this.find(k.sid)) return
    let s: Session | undefined
    const view = this.view(() => s)
    this.list.push(s = blank(k, view))
    this.known = k.sid
    this.resize(s)
    this.inbox.open(k.sid).forEach((d) => view.term.write(d))
    if (k.ws === this.workspace && !this.active) this.activate(s)
    else this.render()
  }

  /** 建一个终端的界面。知道是哪个会话之前，who 返回空 */
  private view(who: () => Session | undefined) {
    return new TerminalView(this.host,
      (d) => {
        const s = who()
        if (!s) return
        this.line.send('write', { sid: s.sid, d })
        if (!/[\r\n]/.test(d)) this.typed = { sid: s.sid, at: performance.now() }
        this.onInput(s, d)
      },
      () => { const s = who(); if (s) this.resize(s) })
  }

  private resize({ sid, view: { term } }: Session) { this.line.send('resize', { sid, cols: term.cols, rows: term.rows }) }

  activate(s: Session) {
    this.workspace = s.ws
    this.last.set(s.ws, s)
    this.select(s)
  }

  private select(s?: Session) {
    this.active = s
    this.list.forEach((x) => x.view.show(this.front && x === s))
    this.onActivate(s)
    this.render()
  }

  cycle(step: number) {
    const tabs = this.visible, n = tabs.length
    if (n && this.active) this.activate(tabs[(tabs.indexOf(this.active) + step + n) % n]!)
  }

  async close(s: Session) {
    // 秘书关了再开还能接着聊，不用问
    const detail = s.role === 'worker' ? '它是秘书派的工人，活没干完的话会算中断。' : `${s.fg || '里面的程序'} 会一起结束。`
    if (s.busy && s.role !== 'secretary' && !await ask({ title: `「${label(s)}」还在运行，要关闭吗？`, detail, yes: '关闭终端' })) return
    if (!this.list.includes(s)) return // 问的时候它自己结束了
    this.line.send('kill', { sid: s.sid })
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
    this.known = this.list[0]?.sid ?? this.known
    if (!this.active && this.workspace) this.switchTo(this.workspace)
    else this.render()
    await Promise.all(this.list.map((s) => this.attach(s, round)))
    if (round === this.round) await this.repay()
  }

  private async attach(s: Session, round: number) {
    const stale = () => round !== this.round || !this.list.includes(s)
    let missed: Missed
    try {
      missed = await this.line.call<Missed>('attach', { sid: s.sid, at: this.inbox.hold(s.sid) })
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
    this.owed.push(...old.filter((o) => !o.role).map((o) => ({ cwd: o.cwd, ws: o.ws, front: last.has(o) })))
    old.forEach((s) => s.view.dispose())
    if (this.known !== undefined) this.inbox.forget(this.known)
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

  render() { if (this.front) this.tabs.show(this.visible, this.active?.sid, !!this.workspace, this.workspace !== SECRETARY) }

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

  apply(states: SessionState[]) {
    for (const { sid, cwd, fg, title, busy, agent, run, quiet, alert, look } of states) {
      const s = this.find(sid)
      if (s) Object.assign(s, { cwd, fg, title, busy, agent, run, quiet, alert, look })
    }
    this.render()
  }
}

const blank = ({ sid, ws, cwd, role }: Kept, view: TerminalView): Session => ({ sid, ws, cwd, role, fg: '', title: '', busy: false, agent: false, run: false, quiet: false, empty: false, look: 0, view })
