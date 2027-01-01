// 窗口里的一台机器：它在侧栏两种模式里各有一组，加上它的工作台、会话。断开、重连都只影响自己
import { AgentList } from './agent-list'
import type { Machine } from './bridge'
import { el } from './label'
import type { Line } from './line'
import { MachineHead } from './machine/head'
import { setLook } from './machine/look'
import { type RemoteFiles, remoteFiles } from './remote-files'
import type { Inbox } from './rejoin'
import { Sessions } from './sessions'
import { Sidebar } from './sidebar'
import type { TabStrip } from './tab-strip'
import type { Entry } from './tree'
import { DirWatch } from './watch'

/** 通到一台机器的几样东西。断开再连还是这一份：预览里没存的文件还指着它 */
export class Reach {
  readonly watch: DirWatch
  readonly files: RemoteFiles
  constructor(readonly line: Line) {
    this.watch = new DirWatch(line)
    this.files = remoteFiles(line)
  }
}

/** 侧栏里的一组：组头，和能折叠起来的内容 */
class Group {
  readonly el = el('section', 'station')
  readonly head = new MachineHead()
  readonly shelf = el('div', 'shelf')
  private timer = 0

  constructor(parent: HTMLElement, machine: string) {
    this.el.dataset.machine = machine
    this.el.append(this.head.el, this.shelf)
    parent.append(this.el)
  }

  /** alone：只有这一台，不用组头 */
  show(station: Station, current: boolean, alone: boolean) {
    const { machine, folded, sessions } = station, shut = folded && !alone
    setLook(this.el, machine.look)
    this.head.el.hidden = alone
    this.head.show({ machine, sessions: sessions.list, current, folded: shut })
    if (this.el.classList.contains('folded') === shut) return
    // 只有折叠、展开时才动，换模式、刚打开窗口时不动
    this.el.classList.add('folding')
    this.el.classList.toggle('folded', shut)
    clearTimeout(this.timer)
    this.timer = window.setTimeout(() => this.el.classList.remove('folding'), 400)
  }

  dispose() {
    this.head.dispose()
    this.el.remove()
  }
}

/** 页面上共用的地方 */
export interface Places { trees: HTMLElement; agents: HTMLElement; terms: HTMLElement; tabs: TabStrip; inbox: Inbox }

export class Station {
  readonly id: string
  readonly sessions: Sessions
  readonly sidebar: Sidebar
  readonly agentList: AgentList
  readonly folders: Group
  readonly agents: Group
  workspaces: string[] = []
  /** 上次用的工作台，还没看过这台时先打开它 */
  last = ''
  /** 折叠着没有，以页面的为准 */
  folded = false
  /** 连上过 */
  booted = false
  /** 外壳说过有这台。没说过的先不显示 */
  known = false
  /** 第几次连上。又断了、又连上了，前一次没做完的就不做了 */
  turn = 0
  machine: Machine

  constructor(readonly reach: Reach, places: Places) {
    const id = this.id = reach.line.machine
    this.machine = { id, label: id, kind: '', look: 0, state: 'joining', text: '', stale: false, undo: false, folded: false }
    this.folders = new Group(places.trees, id)
    this.agents = new Group(places.agents, id)
    this.sessions = new Sessions(reach.line, places.inbox, places.tabs, places.terms)
    this.sidebar = new Sidebar(this.folders.shelf, id, reach.watch, async (path) => (await reach.line.call<{ entries: Entry[] }>('list', { path, hidden: true })).entries)
    this.agentList = new AgentList(this.agents.shelf)
  }

  get heads() { return [this.folders.head, this.agents.head] }
  get on() { return this.machine.state === 'on' }
  /** 该看哪个工作台 */
  get home() { return this.sessions.workspace || (this.workspaces.includes(this.last) ? this.last : this.workspaces[0] ?? '') }

  /** 外壳说了这台现在怎么样 */
  update(machine: Machine) {
    if (!this.known) this.folded = machine.folded
    this.known = true
    this.machine = machine
  }

  /** current：你正在用这台；alone：只有这一台，不分组 */
  render(current: boolean, alone: boolean, showAgents: boolean) {
    const { sessions, sidebar, workspaces } = this, workspace = current ? sessions.workspace : ''
    const agents = sessions.list.filter((s) => s.agent)
    this.folders.el.hidden = !this.known
    this.agents.el.hidden = !this.known || (!alone && !agents.length)
    this.folders.show(this, current, alone)
    this.agents.show(this, current, alone)
    sidebar.mark(workspace, sessions.list)
    if (!showAgents) return
    this.agentList.render(workspaces, workspace, agents, current ? sessions.active?.sid : undefined)
  }

  dispose() {
    this.sidebar.set([])
    this.sessions.dispose()
    this.folders.dispose()
    this.agents.dispose()
  }
}
