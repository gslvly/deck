// 假的一台机器：会话是真的，侧栏只记着有哪些工作台
import type { Machine } from '../../src/bridge.ts'
import type { Line } from '../../src/line.ts'
import type { Inbox } from '../../src/rejoin.ts'
import { Sessions } from '../../src/sessions.ts'
import type { TabStrip } from '../../src/tab-strip.ts'

export class Reach {
  renewed = 0
  watch = { renewAll: () => { this.renewed++ } }
  readonly line: Line
  constructor(line: Line) { this.line = line }
}

export class Station {
  readonly id: string
  readonly sessions: Sessions
  workspaces: string[] = []
  last = ''
  folded = false
  booted = false
  known = false
  turn = 0
  machine: Machine
  folders = { el: { hidden: false } }
  agents = { el: { hidden: false } }
  sidebar = { set() {}, expand() {} }
  readonly reach: Reach
  constructor(reach: Reach, { tabs, inbox, terms }: { tabs: TabStrip; inbox: Inbox; terms: HTMLElement }) {
    this.reach = reach
    this.id = reach.line.machine
    this.machine = { id: this.id, label: this.id, kind: '', look: 0, state: 'joining', text: '', stale: false, undo: false, folded: false }
    this.sessions = new Sessions(reach.line, inbox, tabs, terms)
  }
  get on() { return this.machine.state === 'on' }
  get home() { return this.sessions.workspace || (this.workspaces.includes(this.last) ? this.last : this.workspaces[0] ?? '') }
  update(m: Machine) { this.known = true; this.machine = m }
  dispose() { this.sessions.dispose() }
}
