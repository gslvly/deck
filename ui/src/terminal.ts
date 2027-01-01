// 一个终端：ghostty-web 加按键、剪贴板。只管显示和报告输入，不认识 bridge
import { Browser, Clipboard } from '@wailsio/runtime'
import { FitAddon, init, Terminal } from 'ghostty-web'
import type { Missed } from './bridge'
import { pinyin } from './pinyin'
import { command, MAC, tabCommand } from './platform'

// 里面的 WASM 要先备好才能建终端。它就在脚本里，不用另外去取
await init()

/** 底色就是 base.css 的 --screen；十六种颜色和代码配色同一套 */
const THEME = {
  background: '#07090d', foreground: '#cdd6df', cursor: '#7db8ff', cursorAccent: '#07090d', selectionBackground: '#7db8ff40', selectionForeground: '#f4f8fb',
  black: '#1f2530', red: '#f2777a', green: '#6fd58a', yellow: '#e8c267', blue: '#69a9ff', magenta: '#c09cf2', cyan: '#5bd0c2', white: '#cdd6df',
  brightBlack: '#727d8e', brightRed: '#ff9a96', brightGreen: '#93e8a8', brightYellow: '#f5dc93', brightBlue: '#93c4ff', brightMagenta: '#d8befa', brightCyan: '#8be6da', brightWhite: '#f4f8fb',
}

export class TerminalView {
  readonly el = document.createElement('div')
  readonly term = new Terminal({
    fontFamily: '"MesloLGS Nerd Font Mono", Consolas, Menlo, "Microsoft YaHei", "PingFang SC", monospace',
    fontSize: 14, cursorBlink: true, cursorStyle: 'bar', scrollback: 10000, theme: THEME,
    autoFocus: false, copyOnSelect: false, onLinkActivate: (url) => void Browser.OpenURL(url),
  })
  private fit = new FitAddon()
  /** 正在补几段输出。补的时候终端的应答、改大小都不往外报 */
  private replaying = 0

  constructor(parent: HTMLElement, private onInput: (d: string) => void, onResize: (cols: number, rows: number) => void) {
    this.el.className = 'term'
    parent.append(this.el)
    this.term.loadAddon(this.fit)
    const joined = MAC ? pinyin(this.el) : (d: string) => d
    this.term.open(this.el)
    this.term.attachCustomKeyEventHandler((e) => this.key(e))
    this.term.onData((d) => { if (!this.replaying) onInput(joined(d)) })
    this.term.onResize(({ cols, rows }) => { if (!this.replaying) onResize(cols, rows) })
    // 抢在它前面：它会把选中的字放进隐藏的输入框，等着弹浏览器的菜单
    this.el.addEventListener('contextmenu', (e) => {
      e.preventDefault()
      e.stopPropagation()
      if (!this.copy()) void this.paste()
    }, true)
    new ResizeObserver(() => { if (!this.replaying) this.fit.fit() }).observe(this.el)
    this.fit.fit()
  }

  show(on: boolean) {
    this.el.classList.toggle('active', on)
    if (on) this.term.focus()
  }

  /** 补上断线时错过的输出，画完才返回。里面的查询早就回答过了，终端这次的应答不能再发出去 */
  async replay({ d, cols, rows, reset }: Missed) {
    this.replaying++
    if (reset) this.term.resize(cols, rows) // 按当时的大小画，画完再重排
    await new Promise<void>((done) => this.term.write((reset ? '\x1bc' : '') + d, done))
    if (this.replaying === 1) this.fit.fit()
    this.replaying--
  }

  dispose() {
    this.term.dispose()
    this.el.remove()
  }

  /** 返回 false = 自己处理了，不交给终端 */
  private key(e: KeyboardEvent): boolean {
    if (e.isComposing) return true
    const plain = !e.altKey && !e.metaKey
    const run = (fn: () => void) => {
      e.preventDefault()
      if (e.type === 'keydown') fn()
      return false
    }
    // 有选中时 Ctrl+C 是复制，否则照常发中断。Mac 上是 ⌘C，Ctrl 的都归终端
    const copyKeys = MAC ? command(e) : plain && e.ctrlKey
    if (copyKeys && e.code === 'KeyC' && (e.shiftKey || this.term.hasSelection())) return run(() => this.copy())
    if (copyKeys && e.code === 'KeyV') return run(() => void this.paste())
    // Claude Code 里换行
    if (plain && e.shiftKey && !e.ctrlKey && e.key === 'Enter') return run(() => this.onInput('\x1b\r'))
    // Mac 上按着 ⌥ 打出来的是符号（⌥o 是 ø），照样发；它会当成 Alt，在前面多加一个 ESC
    if (MAC && e.altKey && !e.ctrlKey && !e.metaKey && [...e.key].length === 1) return run(() => this.term.input(e.key))
    // 标签快捷键由外层处理
    if ((e.ctrlKey && e.key === 'Tab') || (tabCommand(e) && ['KeyT', 'KeyW'].includes(e.code))) return false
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
