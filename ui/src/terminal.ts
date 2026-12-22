// 一个终端：xterm.js 加按键、剪贴板。只管显示和报告输入，不认识 bridge
import { Clipboard } from '@wailsio/runtime'
import { FitAddon } from '@xterm/addon-fit'
import { Unicode11Addon } from '@xterm/addon-unicode11'
import { WebglAddon } from '@xterm/addon-webgl'
import { Terminal } from '@xterm/xterm'

const THEME = {
  background: '#0c0c0c', foreground: '#cccccc', cursor: '#ffffff', cursorAccent: '#0c0c0c', selectionBackground: '#3a6ea580',
  black: '#0c0c0c', red: '#c50f1f', green: '#13a10e', yellow: '#c19c00', blue: '#0037da', magenta: '#881798', cyan: '#3a96dd', white: '#cccccc',
  brightBlack: '#767676', brightRed: '#e74856', brightGreen: '#16c60c', brightYellow: '#f9f1a5', brightBlue: '#3b78ff', brightMagenta: '#b4009e', brightCyan: '#61d6d6', brightWhite: '#f2f2f2',
}

export class TerminalView {
  readonly el = document.createElement('div')
  readonly term = new Terminal({
    fontFamily: '"MesloLGS Nerd Font Mono", Consolas, "Microsoft YaHei", monospace',
    fontSize: 14, cursorBlink: true, cursorStyle: 'bar', scrollback: 10000, allowProposedApi: true, theme: THEME,
  })
  renderer = 'dom'
  private fit = new FitAddon()

  constructor(parent: HTMLElement, private onInput: (d: string) => void, onResize: (cols: number, rows: number) => void) {
    this.el.className = 'term'
    parent.append(this.el)
    this.term.loadAddon(this.fit)
    this.term.loadAddon(new Unicode11Addon())
    this.term.unicode.activeVersion = '11'
    this.term.open(this.el)
    this.useWebgl()
    this.term.attachCustomKeyEventHandler((e) => this.key(e))
    this.term.onData(onInput)
    this.term.onResize(({ cols, rows }) => onResize(cols, rows))
    this.el.addEventListener('contextmenu', (e) => {
      e.preventDefault()
      if (!this.copy()) void this.paste()
    })
    new ResizeObserver(() => this.fit.fit()).observe(this.el)
    this.fit.fit()
  }

  show(on: boolean) {
    this.el.classList.toggle('active', on)
    if (on) this.term.focus()
  }

  dispose() {
    this.term.dispose()
    this.el.remove()
  }

  private useWebgl() {
    try {
      const gl = new WebglAddon()
      gl.onContextLoss(() => { gl.dispose(); this.renderer = 'dom' })
      this.term.loadAddon(gl)
      this.renderer = 'webgl'
    } catch (e) {
      console.warn('WebGL 不可用，改用 DOM 渲染', e)
    }
  }

  /** 返回 false = 自己处理了，不交给 xterm */
  private key(e: KeyboardEvent): boolean {
    if (e.isComposing) return true
    const plain = !e.altKey && !e.metaKey
    const run = (fn: () => void) => {
      e.preventDefault()
      if (e.type === 'keydown') fn()
      return false
    }
    // 有选中时 Ctrl+C 是复制，否则照常发中断
    if (plain && e.ctrlKey && e.code === 'KeyC' && (e.shiftKey || this.term.hasSelection())) return run(() => this.copy())
    if (plain && e.ctrlKey && e.code === 'KeyV') return run(() => void this.paste())
    // Claude Code 里换行
    if (plain && e.shiftKey && !e.ctrlKey && e.key === 'Enter') return run(() => this.onInput('\x1b\r'))
    // 标签快捷键由外层处理
    if (e.ctrlKey && (e.key === 'Tab' || (e.shiftKey && ['KeyT', 'KeyW'].includes(e.code)))) return false
    return true
  }

  private copy(): boolean {
    if (!this.term.hasSelection()) return false
    void Clipboard.SetText(this.term.getSelection())
    this.term.clearSelection()
    return true
  }

  /** 剪贴板里没有文字（可能是图片）时把 Ctrl+V 交给程序，Claude Code 会自己去取图 */
  private async paste() {
    const text = await Clipboard.Text().catch(() => '')
    if (text) this.term.paste(text)
    else this.onInput('\x16')
  }
}
