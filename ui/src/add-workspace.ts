// 「添加工作台」：点开是一个路径输入框，边打边列出匹配的文件夹。有好几台机器时，说清加到哪台
import { iconButton } from './icons'
import { el } from './label'

/** 加到哪台。add 失败时抛出的错误直接显示给用户 */
export interface Target {
  id: string
  complete(prefix: string): Promise<string[]>
  add(path: string): Promise<void>
  /** 标明是哪台，只有一台时没有 */
  tag(): HTMLElement | undefined
}

export class AddWorkspace {
  readonly el = el('div', 'add')
  private button = iconButton('add', '添加工作台', { className: 'toggle' })
  private form = el('div', 'form')
  private where = el('div', 'to')
  private input = Object.assign(el('input'), { spellcheck: false, placeholder: '文件夹路径，Tab 补全，回车添加' })
  private error = el('div', 'error')
  private list = el('div', 'matches')
  private matches: string[] = []
  private picked = -1
  private seq = 0
  private target?: Target

  /** current 是正在用的那台 */
  constructor(private current: () => Target, private onClose: () => void) {
    this.form.hidden = true
    this.form.append(this.where, this.input, this.error, this.list)
    this.el.append(this.button, this.form)
    this.button.onclick = () => (this.form.hidden ? this.open(this.current()) : this.close())
    this.input.oninput = () => void this.refresh()
    this.input.onkeydown = (e) => this.key(e)
  }

  open(target: Target, path = '~/', error = '') {
    this.target = target
    this.mark()
    this.form.hidden = false
    this.button.ariaExpanded = 'true'
    this.input.value = path
    this.input.focus()
    void this.refresh()
    this.error.textContent = error
  }

  /** 机器的样子、台数变了，重新标一下 */
  mark() {
    const tag = this.target?.tag()
    this.where.hidden = !tag
    this.where.replaceChildren(...(tag ? ['加到', tag] : []))
  }

  /** 一台机器断开了，不用再往它上面加 */
  lost(id: string) { if (this.target?.id === id) this.close() }

  private close() {
    this.target = undefined
    this.seq++
    this.form.hidden = true
    this.button.ariaExpanded = 'false'
    this.onClose()
  }

  private async refresh() {
    const seq = ++this.seq
    this.error.textContent = ''
    const matches = this.target && this.input.value.trim() ? await this.target.complete(this.input.value.trim()).catch(() => []) : []
    if (seq !== this.seq) return
    this.matches = matches
    this.picked = -1
    this.render()
  }

  private render() {
    this.list.replaceChildren(...this.matches.map((path, i) => {
      const b = el('button', i === this.picked ? 'picked' : '', path)
      b.title = path
      b.onmousedown = (e) => e.preventDefault()
      b.onclick = () => void this.submit(path)
      return b
    }))
    this.list.children[this.picked]?.scrollIntoView({ block: 'nearest' })
  }

  private async submit(path: string) {
    const { target } = this
    if (!path || !target) return
    const seq = ++this.seq
    try {
      await target.add(path)
      if (seq === this.seq) this.close()
    } catch (e) {
      if (seq === this.seq) this.error.textContent = (e as Error).message
    }
  }

  private key(e: KeyboardEvent) {
    if (e.isComposing || e.ctrlKey || e.metaKey) return
    const n = this.matches.length
    if (e.key === 'Enter') void this.submit(this.matches[this.picked] ?? this.input.value.trim())
    else if (e.key === 'Escape') this.close()
    else if (e.key === 'Tab') {
      const path = this.matches[Math.max(this.picked, 0)]
      if (path) { this.input.value = `${path}/`; void this.refresh() }
    } else if ((e.key === 'ArrowDown' || e.key === 'ArrowUp') && n) {
      this.picked = e.key === 'ArrowDown' ? (this.picked + 1) % n : (Math.max(this.picked, 0) - 1 + n) % n
      this.render()
    } else return
    e.preventDefault()
  }
}
