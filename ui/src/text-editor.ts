// 带行号的纯文本编辑框。只管显示和打字，不认识文件
import { el } from './label'

const LINE = 20 // 和 preview.css 里的行高一致

export class TextEditor {
  readonly el = el('div', 'editor')
  onInput = (_text: string) => {}
  private gutter = el('pre', 'gutter')
  private area = Object.assign(el('textarea'), { spellcheck: false, wrap: 'off' })
  private lines = 1

  constructor(text: string, readOnly: boolean) {
    this.area.readOnly = readOnly
    this.el.append(this.gutter, this.area)
    this.area.oninput = () => { this.count(); this.onInput(this.area.value) }
    this.area.onscroll = () => this.number()
    this.area.onkeydown = (e) => this.key(e)
    new ResizeObserver(() => this.number()).observe(this.area)
    this.set(text)
    this.area.setSelectionRange(0, 0)
  }

  /** 换内容，光标和滚动位置尽量不动 */
  set(text: string) {
    const { selectionStart, selectionEnd, scrollTop, scrollLeft } = this.area
    this.area.value = text
    this.area.setSelectionRange(selectionStart, selectionEnd)
    this.count()
    this.area.scrollTo(scrollLeft, scrollTop)
  }

  focus() { this.area.focus({ preventScroll: true }) }
  get scroll() { return this.area.scrollTop }
  set scroll(y: number) { this.area.scrollTop = y }

  private count() {
    this.lines = 1
    for (let i = -1; (i = this.area.value.indexOf('\n', i + 1)) >= 0;) this.lines++
    this.gutter.style.width = `${Math.max(3, String(this.lines).length) + 2}ch`
    this.number()
  }

  /** 只画看得见的行号 */
  private number() {
    const { scrollTop, clientHeight } = this.area
    const first = Math.floor(scrollTop / LINE), last = Math.min(this.lines, first + Math.ceil(clientHeight / LINE) + 1)
    this.gutter.textContent = Array.from({ length: Math.max(0, last - first) }, (_, i) => first + i + 1).join('\n')
    this.gutter.style.transform = `translateY(${first * LINE - scrollTop}px)`
  }

  private key(e: KeyboardEvent) {
    if (e.isComposing || e.ctrlKey || e.altKey || e.metaKey || this.area.readOnly) return
    if (e.key === 'Tab') this.tab(e.shiftKey)
    else if (e.key === 'Enter' && !e.shiftKey) {
      const { value, selectionStart: at } = this.area
      this.insert(`\n${/^[ \t]*/.exec(value.slice(value.lastIndexOf('\n', at - 1) + 1, at))![0]}`)
    } else return
    e.preventDefault()
  }

  /** 选了几行就整体缩进；缩进用制表符还是空格跟着文件走 */
  private tab(back: boolean) {
    const { value, selectionStart: from, selectionEnd: to } = this.area
    const unit = /^\t/m.test(value) ? '\t' : '  '
    if (!back && !value.slice(from, to).includes('\n')) return this.insert(unit)
    const start = from ? value.lastIndexOf('\n', from - 1) + 1 : 0
    const old = value.slice(start, to)
    const next = old.replace(back ? /^(\t| {1,2})/gm : /^(?=[^\n])/gm, back ? '' : unit)
    if (next === old) return
    this.area.setSelectionRange(start, to)
    this.insert(next)
    if (from !== to) this.area.setSelectionRange(start, start + next.length)
  }

  /** 直接改 value 会丢掉撤销记录，这样改能用 Ctrl+Z 退回 */
  private insert(text: string) { document.execCommand(text ? 'insertText' : 'delete', false, text) }
}
