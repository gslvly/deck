// 页面到外壳的连接：请求带 id 等回应，事件按类型分发。shell: / dock: 开头的由外壳处理，其余转给 WSL 里的 deck bridge
import { JSONStream } from '@wailsio/runtime'

export interface Alert { kind: 'approval' | 'done'; title?: string; message?: string; subtype?: string; tool?: string; detail?: string }
export interface SessionState { sid: number; ws: string; cwd: string; fg: string; title: string; /** 开着程序 */ busy: boolean; agent: boolean; /** 真的在运行：智能体打开着没干活不算 */ run: boolean; /** 有一阵没动静了 */ quiet: boolean; alert?: Alert; card: boolean }

export interface Events {
  shell: { selftest: string; started: number; workspace: string; agents: boolean; previewWidth: number; open?: string[] | null }
  workspaces: { list: string[] }
  state: { sessions: SessionState[]; connected: boolean; bar: boolean; undo: boolean }
  ready: { home: string; distro: string }
  open: { path: string }
  new: object
  /** 窗口刚从藏着变成打开，还是透明的，等页面画好第一帧 */
  enter: object
  /** 从资源管理器拖进来的文件，Windows 路径 */
  dropped: { files: string[] }
  fs: { path: string }
  activate: { sid: number }
  data: { sid: number; d: string }
  exit: { sid: number; code: number }
  'bridge-exit': object
  where: { main: boolean; dock: boolean; solid: boolean; x: number; y: number; w: number; h: number; focus: string; movedByUser: boolean }
}

export class Bridge {
  private stream
  private nextId = 1
  private waiting = new Map<number, PromiseWithResolvers<any>>()
  private handlers = new Map<string, ((e: any) => void)[]>()

  constructor(name: 'main' | 'dock') {
    this.stream = JSONStream(name)
    this.stream.onmessage = (ev: MessageEvent) => this.receive(ev.data)
    // 转给 WSL 的请求不会再有回应了
    this.on('bridge-exit', () => {
      this.waiting.forEach((p) => p.reject(new Error('WSL 连接已断开')))
      this.waiting.clear()
    })
  }

  on<K extends keyof Events>(type: K, fn: (e: Events[K]) => void) {
    this.handlers.set(type, [...(this.handlers.get(type) ?? []), fn])
  }

  call<T>(m: string, args: object = {}): Promise<T> {
    const id = this.nextId++
    const p = Promise.withResolvers<T>()
    this.waiting.set(id, p)
    this.stream.send({ id, m, ...args })
    return p.promise
  }

  /** 不等回应 */
  send(m: string, args: object = {}) {
    this.stream.send({ m, ...args })
  }

  private receive(msg: any) {
    if (msg.t) return this.handlers.get(msg.t)?.forEach((fn) => fn(msg))
    const p = this.waiting.get(msg.id)
    this.waiting.delete(msg.id)
    if (msg.e !== undefined) p?.reject(new Error(msg.e))
    else p?.resolve(msg.r)
  }
}
