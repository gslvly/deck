// 目录树里新建时填名字的那一行。回车或点别处就创建，留空或按 Esc 就算了
import { fileIcon, folderIcon } from './file-icons'
import { el } from './label'

export class NameInput {
  readonly el = el('div', 'naming')
  private input = Object.assign(el('input'), { spellcheck: false })
  private error = el('div', 'error')
  private opened = new AbortController()
  private busy = false

  /** create 失败时抛出的错误直接显示给用户，entered 是按回车创建的；onClose 在收起、焦点没处去时调用 */
  constructor(folder: boolean, private create: (name: string, entered: boolean) => Promise<void>, private onClose: () => void) {
    this.input.placeholder = folder ? '文件夹名字，回车创建' : '文件名字，回车创建'
    const row = el('div', 'row')
    let icon = folder ? folderIcon() : fileIcon('')
    row.append(icon, this.input)
    this.el.append(row, this.error)
    this.input.oninput = () => {
      this.error.textContent = ''
      if (folder) return
      const next = fileIcon(this.input.value.trim()) // 边打边换成那种文件的图标
      icon.replaceWith(next)
      icon = next
    }
    this.input.onkeydown = (e) => this.key(e)
    // 切到别的窗口不算点别处，回来接着填
    this.input.onblur = () => { if (document.hasFocus()) void this.submit(false) }
    addEventListener('mousedown', (e) => { if (!this.el.contains(e.target as Node)) void this.submit(false) }, { signal: this.opened.signal, capture: true })
  }

  focus() {
    this.input.focus()
    this.el.scrollIntoView({ block: 'nearest' })
  }

  private async submit(entered: boolean) {
    if (this.busy || this.opened.signal.aborted) return
    const name = this.input.value.trim()
    // 已经提示过建不了，还点别处，就是不建了
    if (!name || !this.el.isConnected || (!entered && this.error.textContent)) return this.close()
    this.busy = true
    try {
      await this.create(name, entered)
      this.close()
    } catch (e) {
      this.error.textContent = (e as Error).message
    } finally {
      this.busy = false
    }
  }

  private close() {
    this.opened.abort()
    const focused = document.activeElement === this.input
    this.el.remove()
    if (focused) this.onClose()
  }

  private key(e: KeyboardEvent) {
    if (e.isComposing) return
    if (e.key === 'Enter') void this.submit(true)
    else if (e.key === 'Escape') this.close()
    else return
    e.preventDefault()
    e.stopPropagation()
  }
}
