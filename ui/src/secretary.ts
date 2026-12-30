// 侧栏最上面固定的「秘书」：点了切到它的终端，没开着就由外层去开。只管显示和报告点击
import { icon, iconButton } from './icons'
import { dotClass, el } from './label'
import type { Session } from './sessions'

export class SecretaryEntry {
  onOpen = () => {}
  onFresh = () => {}
  private go = el('button', 'row')
  private dot = el('span', 'dot')
  private fresh = iconButton('fresh', '新对话，不接着原来的聊', { className: 'act' })

  constructor(private host: HTMLElement) {
    this.go.append(icon('secretary'), el('span', 'name', '秘书'), this.dot)
    this.go.title = '有事和它说一声，它派人去各个仓库办，办完来汇报'
    this.go.onclick = () => this.onOpen()
    this.fresh.onclick = () => this.onFresh()
    host.onmousedown = (e) => e.preventDefault() // 不抢终端的焦点
    host.append(this.go, this.fresh)
  }

  /** current：正在看它 */
  show(session: Pick<Session, 'alert' | 'run' | 'quiet'> | undefined, current: boolean) {
    const dot = session ? dotClass(session) : 'dot'
    if (this.dot.className !== dot) this.dot.className = dot
    this.dot.hidden = dot.trim() === 'dot'
    this.go.classList.toggle('current', current)
    this.host.classList.toggle('asleep', !session)
  }
}
