// 侧栏「智能体」模式：每个工作台一行，下面是它里面正在运行的智能体。只管显示和报告点击
import { base, el, label, parentHint } from './label'
import type { SessionState } from './bridge'
import { lamp } from './lamp'

export type Agent = Omit<SessionState, 'card'>
const STATES = { approval: '待审批', done: '已完成' }

export class AgentList {
  onAgent = (_sid: number) => {}
  onWorkspace = (_ws: string) => {}
  private current?: number

  constructor(private host: HTMLElement) {}

  render(workspaces: string[], workspace: string, agents: Agent[], current?: number) {
    const groups = workspaces.map((ws) => {
      const group = el('div', 'group')
      group.append(this.header(ws, workspaces, ws === workspace), ...agents.filter((a) => a.ws === ws).map((a) => this.row(a, a.sid === current)))
      return group
    })
    this.host.replaceChildren(...groups)
    if (!agents.length) this.host.append(el('p', '', '没有正在运行的智能体。在终端里运行 claude、codex 等，就会列在这里。'))
    if (current !== this.current) this.host.querySelector('.agent.current')?.scrollIntoView({ block: 'nearest' })
    this.current = current
  }

  private header(ws: string, all: string[], current: boolean) {
    const h = Object.assign(el('div', `group-name${current ? ' current' : ''}`), { title: ws })
    h.append(el('span', 'name', base(ws)), el('span', 'hint', parentHint(ws, all)))
    return pressable(h, () => this.onWorkspace(ws))
  }

  private row(a: Agent, current: boolean) {
    const r = Object.assign(el('div', `agent${current ? ' current' : ''}`), { title: `${label(a)}\n${a.cwd}` })
    const kind = a.alert?.kind
    r.append(lamp(a), el('span', 'name', label(a)), el('span', 'where', where(a)), el('span', `state ${kind ?? ''}`, kind && STATES[kind]))
    return pressable(r, () => this.onAgent(a.sid))
  }
}

/** 按下就算：状态一变整个列表会重画，等松开再算会丢点击。也不抢终端的焦点 */
function pressable(e: HTMLElement, fn: () => void) {
  e.onmousedown = (ev) => { ev.preventDefault(); if (ev.button === 0) fn() }
  return e
}

/** 程序名 · 在工作台里的哪个目录；名字已经是程序名、目录就是工作台时不重复写 */
function where({ ws, cwd, fg, title }: Agent) {
  const root = ws.replace(/\/$/, '') + '/'
  const dir = cwd === ws ? '' : cwd.startsWith(root) ? cwd.slice(root.length) : cwd
  return [title && fg, dir].filter(Boolean).join(' · ') || '工作台根目录'
}
