// 添加、编辑服务器时挑外观：一排徽记，指着哪个哪个就动
import { el } from '../label'
import { Emblem } from './emblem'
import { CHOICES, lookName, setLook } from './look'

export class LookPicker {
  onPick = (_look: number) => {}
  readonly el = el('div', 'looks')
  private buttons = new Map<number, { button: HTMLButtonElement; emblem: Emblem }>()

  /** taken 是别的机器已经用着的，还能选，只是标出来 */
  constructor(public value: number, taken: number[] = []) {
    this.el.role = 'group'
    this.el.ariaLabel = '外观'
    for (const look of CHOICES) {
      const button = el('button'), emblem = new Emblem(34), used = taken.includes(look)
      button.type = 'button'
      button.title = button.ariaLabel = lookName(look) + (used ? '，别的服务器在用' : '')
      button.classList.toggle('taken', used)
      setLook(button, look)
      button.append(emblem.el)
      button.onclick = () => this.pick(look)
      button.onpointerenter = () => emblem.touch(true)
      button.onpointerleave = () => emblem.touch(false)
      this.buttons.set(look, { button, emblem })
      this.el.append(button)
    }
    this.mark()
  }

  private pick(look: number) {
    this.value = look
    this.mark()
    this.onPick(look)
  }

  /** 选中的一直在动 */
  private mark() {
    for (const [look, { button, emblem }] of this.buttons) {
      button.ariaPressed = String(look === this.value)
      emblem.show({ look, state: 'on', busy: look === this.value })
    }
  }
}
