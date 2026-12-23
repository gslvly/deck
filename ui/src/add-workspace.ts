// 「添加工作台」：点开是一个路径输入框，边打边列出匹配的文件夹
import { iconButton } from './icons'
import { el } from './label'

export class AddWorkspace {
  readonly el = el('div', 'add')
  private button = iconButton('add', '添加工作台', { className: 'toggle' })
  private form = el('div', 'form')
  private input = Object.assign(el('input'), { spellcheck: false, placeholder: '文件夹路径，Tab 补全，回车添加' })
  private error = el('div', 'error')
  private list = el('div', 'matches')
  private matches: string[] = []
  private picked = -1
  private seq = 0

  /** add 失败时抛出的错误直接显示给用户 */
  constructor(private complete: (prefix: string) => Promise<string[]>, private add: (path: string) => Promise<void>, private onClose: () => void) {
    this.form.hidden = true
    this.form.append(this.input, this.error, this.list)
    this.el.append(this.button, this.form)
    this.button.onclick = () => (this.form.hidden ? this.open() : this.close())
    this.input.oninput = () => void this.refresh()
    this.input.onkeydown = (e) => this.key(e)
  }

  open(path = '~/', error = '') {
    this.form.hidden = false
    this.button.ariaExpanded = 'true'
    this.input.value = path
    this.input.focus()
    void this.refresh()
    this.error.textContent = error
  }

  private close() {
    this.seq++
    this.form.hidden = true
    this.button.ariaExpanded = 'false'
    this.onClose()
  }

  private async refresh() {
    const seq = ++this.seq
    this.error.textContent = ''
    const matches = this.input.value.trim() ? await this.complete(this.input.value.trim()).catch(() => []) : []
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
    if (!path) return
    const seq = ++this.seq
    try {
      await this.add(path)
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
