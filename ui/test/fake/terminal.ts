// 假的终端：写了什么、有没有露出来
import type { Missed } from '../../src/bridge.ts'

export class TerminalView {
  written = ''
  shown = false
  gone = false
  term = { cols: 80, rows: 24, write: (d: string) => { this.written += d }, focus() {} }
  show(on: boolean) { this.shown = on }
  async replay({ d, reset }: Missed) { this.written = reset ? d : this.written + d }
  dispose() { this.gone = true }
}
