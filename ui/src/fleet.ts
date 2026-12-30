// 窗口里的所有机器：谁在、谁先谁后、你正在用哪台，把外壳的消息分给各台。只有一台时和不分机器一样
import type { Bridge, Events, Machine } from './bridge'
import { arrange, SECRETARY } from './label'
import { Line } from './line'
import { Inbox } from './rejoin'
import type { Session } from './sessions'
import { Reach, Station, type Places } from './station'

export class Fleet {
  /** 本机排第一，永远在 */
  stations: Station[] = []
  current: Station
  /** 建好一台，外层接上它报告的事 */
  onCreate = (_s: Station) => {}
  /** 第一次连上，先打开从外面要它打开的 */
  onBoot = async (_s: Station) => {}
  /** 第一次连上，该看的都打开了 */
  onReady = (_s: Station) => {}
  /** 要重新显示 */
  onChange = () => {}
  onOutput = (_sid: number, _size: number) => {}
  /** 从窗口里去掉了 */
  onGone = (_s: Station) => {}
  private bridge: Bridge
  private reaches = new Map<string, Reach>()
  private inbox = new Inbox()
  private places: Places
  /** 想去的那台还没出现，一出现就切过去 */
  private wanted?: string

  /** wire 在建第一台之前调用，接上它报告的事 */
  constructor(bridge: Bridge, places: Omit<Places, 'inbox'>, wire: (fleet: Fleet) => void) {
    this.bridge = bridge
    this.places = { ...places, inbox: this.inbox }
    wire(this)
    this.current = this.ensure('')
    this.current.known = true
    this.current.sessions.face(true)
    bridge.on('state', (s) => this.apply(s))
    bridge.on('workspaces', ({ at = '', list, current = '' }) => this.list(this.ensure(at), list, current))
    bridge.on('ready', (e) => void this.ready(this.ensure(e.at ?? ''), e))
    bridge.on('bridge-exit', ({ at = '', kept }) => {
      const s = this.ensure(at)
      s.turn++
      s.sessions.lost(kept)
      this.onChange()
    })
    bridge.on('visit', ({ at = '' }) => this.meet(at))
    bridge.on('data', ({ sid, d, at }) => {
      const sessions = this.holding(sid)?.sessions
      if (!sessions?.echoing(sid)) this.onOutput(sid, d.length)
      if (this.inbox.take(sid, d, at)) sessions?.find(sid)?.view.term.write(d)
    })
    bridge.on('opened', ({ at = '', ...e }) => this.ensure(at).sessions.join(e))
    bridge.on('exit', ({ sid }) => {
      this.inbox.drop(sid)
      this.holding(sid)?.sessions.exited(sid)
    })
  }

  get(id: string) { return this.stations.find((s) => s.id === id) }
  /** 哪台上有这个会话 */
  holding(sid: number) { return this.stations.find((s) => s.sessions.find(sid)) }
  /** 外壳说过有的 */
  get shown() { return this.stations.filter((s) => s.known) }
  /** 只有本机 */
  get alone() { return this.shown.length === 1 }
  /** 连着的那些机器上的会话。断着的那台，里面的事现在办不了，不算 */
  get live(): Session[] { return this.stations.filter((s) => s.on).flatMap((s) => s.sessions.list) }

  /** 刚打开窗口：上次在用哪台、哪个工作台 */
  start(id: string, workspace: string) {
    const s = this.ensure(id)
    s.last = workspace
    this.face(s)
  }

  /** 切到一台的一个工作台并展开 */
  show(s: Station, ws: string) {
    this.face(s)
    s.sessions.show(ws)
    s.sidebar.expand(ws)
  }

  /** 切到秘书，它在本机上 */
  showSecretary() {
    this.face(this.stations[0]!)
    this.current.sessions.show(SECRETARY)
  }

  /** 切到一台：回到上次在它那里看的 */
  go(s: Station) {
    this.face(s)
    if (!s.sessions.workspace && s.booted && s.home) this.show(s, s.home)
    else s.sessions.resume()
  }

  /** 切到一台刚要连进来的，可能还没出现 */
  meet(id: string) {
    const s = this.get(id)
    if (s?.known) { this.fold(s, false); return this.go(s) }
    this.wanted = id
  }

  /** 折叠、展开侧栏里的一组 */
  fold(s: Station, folded: boolean) {
    if (s.folded === folded) return
    s.folded = folded
    this.bridge.send('shell:fold', { at: s.id, folded })
    this.onChange()
  }

  /** 键盘回到终端 */
  focus() { this.current.sessions.active?.view.term.focus() }

  activate(sid: number) {
    const s = this.holding(sid)
    if (!s) return
    this.face(s)
    s.sessions.activate(s.sessions.find(sid)!)
  }

  openIn(s: Station, ws: string, dir: string) {
    this.face(s)
    return s.sessions.openIn(ws, dir)
  }

  private face(s: Station) {
    this.wanted = undefined
    if (s === this.current) return
    this.current.sessions.face(false)
    this.current = s
    s.sessions.face(true)
  }

  /** 通到一台机器的那几样，断开过也还是原来的 */
  private reach(id: string) {
    const old = this.reaches.get(id)
    if (old) return old
    const made = new Reach(new Line(this.bridge, id))
    this.reaches.set(id, made)
    return made
  }

  private ensure(id: string) {
    const old = this.get(id)
    if (old) return old
    const s = new Station(this.reach(id), this.places)
    s.folders.el.hidden = s.agents.el.hidden = true
    this.stations.push(s)
    this.onCreate(s)
    return s
  }

  private apply({ sessions, machines, current }: Events['state']) {
    for (const m of machines) this.ensure(m.id).update(m)
    this.sort(machines)
    for (const s of this.stations.filter((s) => s.known && s.id && !machines.some((m) => m.id === s.id))) this.remove(s, current)
    for (const s of this.stations) s.sessions.apply(sessions.filter((x) => (x.at ?? '') === s.id))
    const next = this.wanted === undefined ? undefined : this.get(this.wanted)
    if (next?.known) this.meet(next.id)
    else if (!this.current.known) this.go(this.stations[0]!) // 上次在用的那台已经不连了
    this.onChange()
  }

  private sort(machines: Machine[]) {
    const place = (s: Station) => { const i = machines.findIndex((m) => m.id === s.id); return i < 0 ? Infinity : i }
    this.stations = this.stations.map((s) => [place(s), s] as const).sort(([a], [b]) => (a === b ? 0 : a - b)).map(([, s]) => s)
    arrange(this.places.trees, this.stations.map((s) => s.folders.el))
    arrange(this.places.agents, this.stations.map((s) => s.agents.el))
  }

  /** 去掉了一台。正在用它的话，换到外壳说的那台：改了地址的是新的那台，别的是本机 */
  private remove(s: Station, next: string) {
    this.stations = this.stations.filter((x) => x !== s)
    this.bridge.abandon(s.id)
    if (s === this.current) this.go(this.get(next) ?? this.stations[0]!)
    s.dispose()
    this.onGone(s)
  }

  private list(s: Station, list: string[], current: string) {
    const { sessions } = s, at = s.workspaces.indexOf(sessions.workspace)
    s.workspaces = list
    if (current) s.last = current
    s.sidebar.set(list)
    sessions.keep(list)
    // 当前的被移除了，换到它旁边那个
    if (at >= 0 && !list.includes(sessions.workspace)) {
      const next = list[Math.min(at, list.length - 1)] ?? ''
      if (s === this.current) this.show(s, next)
      else { sessions.workspace = ''; s.last = next }
    }
    this.onChange()
  }

  private async ready(s: Station, { keep, fresh, sessions: kept }: Events['ready']) {
    const mine = ++s.turn
    s.reach.watch.renewAll()
    if (s.booted && (!keep || fresh)) return s.sessions.reopen()
    if (keep) await s.sessions.adopt(kept ?? []) // 先接回来再切工作台，不然会以为里面没有终端，多开一个
    if (s.booted || mine !== s.turn || !this.stations.includes(s)) return
    s.booted = true
    await this.onBoot(s)
    if (s === this.current && s.sessions.empty && s.home) this.show(s, s.home) // 没连着时可能已经点过一个工作台
    this.onChange()
    this.onReady(s)
  }
}
