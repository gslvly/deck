// 侧栏里一台机器的组头：徽记、名字、有什么事。只管显示和报告点击
import type { Machine, SessionState } from '../bridge'
import { iconButton } from '../icons'
import { el, urgent } from '../label'
import { Banner } from './emblem'
import { setLook } from './look'

type Known = Pick<SessionState, 'alert' | 'run' | 'quiet'>
export interface HeadInfo { machine: Machine; sessions: Known[]; /** 你正在用这台 */ current: boolean; folded: boolean }

const NOTES: Partial<Record<Machine['state'], string>> = { joining: '连接中', off: '没连上', paused: '未连接' }

export class MachineHead {
  onToggle = () => {}
  onAdd = () => {}
  onRetry = () => {}
  /** 点了开关：断着就连，连着就断 */
  onPower = () => {}
  onMenu = (_e: MouseEvent) => {}
  readonly el = el('div', 'machine-head')
  private go = el('button', 'fold')
  private name = el('span', 'name')
  private note = el('span', 'note-line')
  private dot = el('span', 'dot')
  private add = iconButton('add', '添加工作台', { className: 'act' })
  private retry = iconButton('retry', '重新连接', { className: 'act' })
  private power = iconButton('power', '', { className: 'act' })
  private banner = new Banner(this.el, { x: 25, r: 11.5 })

  constructor() {
    this.go.append(this.name, this.note, this.dot)
    this.el.append(this.go, this.add, this.retry, this.power)
    this.el.onmousedown = (e) => e.preventDefault() // 不抢终端的焦点
    this.el.oncontextmenu = (e) => { e.preventDefault(); this.onMenu(e) }
    this.go.onclick = () => this.onToggle()
    this.add.onclick = () => this.onAdd()
    this.retry.onclick = () => this.onRetry()
    this.power.onclick = () => this.onPower()
  }

  show({ machine, sessions, current, folded }: HeadInfo) {
    const { label, kind, look, state, text, stale } = machine, waiting = urgent(sessions), busy = sessions.some((s) => s.run && !s.quiet)
    setLook(this.el, look)
    this.el.dataset.state = state
    this.el.classList.toggle('current', current)
    this.el.classList.toggle('folded', folded)
    this.go.ariaExpanded = String(!folded)
    this.go.title = text || `${label}（${kind}）`
    if (this.name.textContent !== label) this.name.textContent = label
    const note = stale ? '要升级' : NOTES[state] ?? kind
    if (this.note.textContent !== note) this.note.textContent = note
    // 折叠着看不见里面的灯，有事就挂在组头上
    const dot = `dot ${folded && state === 'on' ? waiting : ''}`.trim()
    if (this.dot.className !== dot) this.dot.className = dot
    this.dot.hidden = dot === 'dot'
    this.add.hidden = state !== 'on'
    this.add.title = this.add.ariaLabel = `在 ${label} 上添加工作台`
    this.retry.hidden = state !== 'off'
    this.retry.title = this.retry.ariaLabel = stale ? `升级 ${label} 上的 deck` : '重新连接'
    this.power.hidden = !machine.id || state === 'off' // 本机没有开关；没连上的给「重新连接」
    this.power.title = this.power.ariaLabel = state === 'paused' ? `连接 ${label}` : `断开 ${label}，终端留在上面跑`
    this.banner.show({ look, state, busy })
  }

  dispose() { this.banner.dispose(); this.el.remove() }
}
