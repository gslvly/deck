// 标题栏右边的最小化、最大化、关闭。窗口没有系统边框，得自己画
import { Events, Window } from '@wailsio/runtime'
import { iconButton, setIcon } from './icons'
import { el } from './label'
import { morph } from './light/dust'

export class WindowButtons {
  readonly el = el('div', 'caption')
  private size = iconButton('maximize', '最大化')
  private big = false

  constructor() {
    const min = iconButton('minimize', '最小化'), close = iconButton('close', '关闭', { className: 'close' })
    min.onclick = () => void Window.Minimise()
    this.size.onclick = () => void Window.ToggleMaximise()
    close.onclick = () => void Window.Close()
    this.el.append(min, this.size, close)
    for (const b of this.el.children) (b as HTMLElement).tabIndex = -1
    for (const name of ['WindowMaximise', 'WindowUnMaximise', 'WindowRestore']) Events.On(`common:${name}`, () => void this.sync())
    void this.sync()
  }

  /** 窗口也可能是拖到屏幕顶上、按 Win+↑ 变大的，以它自己说的为准 */
  private async sync() {
    const big = await Window.IsMaximised().catch(() => false)
    const icon = this.size.firstElementChild as SVGSVGElement
    if (big !== this.big) void morph(icon, () => setIcon(icon, big ? 'restore' : 'maximize'))
    this.big = big
    this.size.title = this.size.ariaLabel = big ? '还原' : '最大化'
    // 最大化时四边不能拖着改大小，不然贴着屏幕顶上抓标题栏会抓空
    ;(window as { _wails?: { setResizable?(on: boolean): void } })._wails?.setResizable?.(!big)
  }
}
