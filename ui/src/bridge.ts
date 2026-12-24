// 页面到外壳的连接：请求带 id 等回应，事件按类型分发。shell: / dock: 开头的由外壳处理，其余转给 deck bridge，它可能在 WSL、本机或者 SSH 那头
import { JSONStream } from '@wailsio/runtime'
import type { Kept } from './rejoin'

export interface Alert { kind: 'approval' | 'done'; title?: string; message?: string; subtype?: string; tool?: string; detail?: string }
export interface SessionState { sid: number; ws: string; cwd: string; fg: string; title: string; /** 开着程序 */ busy: boolean; agent: boolean; /** 真的在运行：智能体打开着没干活不算 */ run: boolean; /** 有一阵没动静了 */ quiet: boolean; alert?: Alert; card: boolean }

/** attach 的回应：从 at 到现在错过的输出。reset 表示接不上了，d 是从头画一遍要的，按 cols×rows 画 */
export interface Missed { d: string; at: number; cols: number; rows: number; reset: boolean }

/** 在 Deck 里添加的服务器。key 是密钥文件，空的就是用密码 */
export interface ServerInfo { name?: string; host: string; port: number; user: string; key?: string }
export interface Place extends ServerInfo { id: string; label: string }
/** self 是这个窗口连的，空的是这台电脑；hosts 是 ~/.ssh/config 里的 */
export interface PlaceList { self: string; here: { name: string; kind: string }; servers: Place[]; hosts: string[] }
export interface KeyFile { path: string; name: string; from: string }
/** 试着连一次的结果：要先确认指纹，或者要密钥的口令；都没有就是连上了 */
export interface Tried { trust?: { key: string; print: string; changed: boolean }; passphrase?: boolean }

export interface Events {
  shell: { selftest: string; started: number; workspace: string; agents: boolean; previewWidth: number; open?: string[] | null; /** 经 SSH 连的是哪台；本机和 WSL 是空的 */ host?: string }
  workspaces: { list: string[] }
  state: { sessions: SessionState[]; connected: boolean; bar: boolean; undo: boolean; host?: string }
  /** keep：断线后终端还在那头跑，sessions 是还开着的；fresh：那头是新起的，以前的终端都不在了 */
  ready: { home: string; distro: string; keep?: boolean; fresh?: boolean; sessions?: Kept[] | null }
  open: { path: string }
  new: object
  /** 从托盘点了「连接服务器」 */
  places: object
  /** 正在连的服务器到哪一步了 */
  'place-step': { step: 'login' | 'check' | 'install' | 'open' }
  /** 窗口刚从藏着变成打开，还是透明的，等页面画好第一帧 */
  enter: object
  /** 从资源管理器拖进来的文件，Windows 路径 */
  dropped: { files: string[] }
  fs: { path: string }
  activate: { sid: number }
  /** at：到这一段为止一共出了多少，接回时从这里补 */
  data: { sid: number; d: string; at?: number }
  exit: { sid: number; code: number }
  /** text 直接给用户看；kept：终端还在那头跑着 */
  'bridge-exit': { text?: string; kept?: boolean }
  /** 后台做的事没做成 */
  tell: { title: string; text?: string }
  where: { main: boolean; dock: boolean; solid: boolean; x: number; y: number; w: number; h: number; focus: string; movedByUser: boolean }
}

export class Bridge {
  private stream
  private nextId = 1
  private waiting = new Map<number, PromiseWithResolvers<any> & { m: string }>()
  private handlers = new Map<string, ((e: any) => void)[]>()

  constructor(name: 'main' | 'dock') {
    this.stream = JSONStream(name)
    this.stream.onmessage = (ev: MessageEvent) => this.receive(ev.data)
    // 转给 bridge 的请求不会再有回应了。管服务器的归外壳，断着的时候正要用
    this.on('bridge-exit', () => {
      for (const [id, p] of this.waiting) {
        if (p.m.startsWith('place:')) continue
        this.waiting.delete(id)
        p.reject(new Error('连接已断开'))
      }
    })
  }

  on<K extends keyof Events>(type: K, fn: (e: Events[K]) => void) {
    this.handlers.set(type, [...(this.handlers.get(type) ?? []), fn])
  }

  call<T>(m: string, args: object = {}): Promise<T> {
    const id = this.nextId++
    const p = Promise.withResolvers<T>()
    this.waiting.set(id, { ...p, m })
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
