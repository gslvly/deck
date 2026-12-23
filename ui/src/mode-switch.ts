// 侧栏顶部的「文件夹 / 智能体」切换：选中的那个带字，另一个只有图标，底块在两个之间滑。只管显示和报告点击
import type { SessionState } from './bridge'
import { iconButton } from './icons'
import { el, urgent } from './label'

export class ModeSwitch {
  readonly el = el('div', 'modes')
  onPick = (_agents: boolean) => {}
  private folders = iconButton('folders', '文件夹', { say: true })
  private agents = iconButton('agents', '智能体', { say: true })
  private count = el('span', 'count')

  constructor() {
    this.folders.title = '每个工作台的目录树'
    this.agents.title = '每个工作台里正在运行的智能体'
    this.agents.append(this.count)
    this.el.append(this.folders, this.agents)
    this.el.onmousedown = (e) => e.preventDefault() // 不抢终端的焦点
    this.folders.onclick = () => this.onPick(false)
    this.agents.onclick = () => this.onPick(true)
  }

  show(agents: boolean) {
    this.folders.classList.toggle('on', !agents)
    this.agents.classList.toggle('on', agents)
  }

  /** 数字是在运行的智能体总数，颜色跟着其中最要紧的状态 */
  mark(agents: Pick<SessionState, 'alert' | 'run' | 'quiet'>[]) {
    this.count.textContent = agents.length ? String(agents.length) : ''
    this.count.className = `count ${urgent(agents)}`
  }
}
