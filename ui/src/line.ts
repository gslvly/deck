// 通到一台机器的那一路：发出去的带上是哪台，只收它的事件
import type { Bridge, Handler } from './bridge'

export class Line {
  readonly machine: string
  private bridge: Pick<Bridge, 'on' | 'call' | 'send'>

  constructor(bridge: Pick<Bridge, 'on' | 'call' | 'send'>, machine: string) {
    this.bridge = bridge
    this.machine = machine
  }

  on<K extends 'ready' | 'bridge-exit' | 'workspaces' | 'fs'>(type: K, fn: Handler<K>) {
    this.bridge.on(type, (e) => { if ((e.at ?? '') === this.machine) fn(e) })
  }

  call<T>(m: string, args: object = {}) { return this.bridge.call<T>(m, this.mark(args), this.machine) }
  send(m: string, args: object = {}) { this.bridge.send(m, this.mark(args)) }

  /** 带会话编号的，外壳看编号就知道是哪台；attach 的 at 还另有意思 */
  private mark(args: object) { return 'sid' in args || 'sids' in args ? args : { at: this.machine, ...args } }
}
