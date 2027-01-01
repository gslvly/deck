// 页面到外壳的连接：请求带 id 等回应，事件按类型分发。shell: / dock: / place: 开头的由外壳处理，其余转给 deck bridge。
// 一个窗口里有好几台机器，各有各的 bridge，在 WSL、本机或者 SSH 那头；和某一台打交道用 line.ts
import { Stream, type WailsSocket } from '@wailsio/runtime'
import type { Kept } from './rejoin'
import { Wire, type Dialer } from './wire'

export interface Alert { kind: 'approval' | 'done'; title?: string; message?: string; subtype?: string; tool?: string; detail?: string; /** 信任卡片问的是哪个文件夹 */ dir?: string }
export type Role = 'secretary' | 'worker'
/** role：秘书，或者它派的工人；普通终端没有 */
export interface SessionState { sid: number; role?: Role; ws: string; cwd: string; fg: string; title: string; /** 开着程序 */ busy: boolean; agent: boolean; /** 真的在运行：智能体打开着没干活不算 */ run: boolean; /** 有一阵没动静了 */ quiet: boolean; /** 空终端：停在提示符上，里面什么都没剩，也没有事找人 */ empty: boolean; alert?: Alert; card: boolean; /** 在哪台机器上 */ at: string; /** 那台机器的外观编号 */ look: number; /** 卡片上写给它的话，还有几句没交过去 */ held?: number }

/** 一台机器。id 是空的就是本机。joining：正在连、在装 deck、在自动重连；off：不会自己好了，要用户点重连；paused：用户没让它连着。text 是没连上时给人看的说明 */
export interface Machine { id: string; label: string; kind: string; look: number; state: 'on' | 'joining' | 'off' | 'paused'; text: string; /** 那头跑着的是旧版，等用户点升级。这时 state 是 off */ stale: boolean; /** 有可以撤销的文件操作 */ undo: boolean; folded: boolean }

/** 秘书要用的服务器没连着，在等用户点连接。what 是要在那台上干什么，text 是点过以后没连上的原因 */
export interface Door { n: number; at: string; what: string[]; text?: string }

/** attach 的回应：从 at 到现在错过的输出。reset 表示接不上了，d 是从头画一遍要的，按 cols×rows 画 */
export interface Missed { d: string; at: number; cols: number; rows: number; reset: boolean }

/** 在 Deck 里添加的服务器。key 是密钥文件，空的就是用密码 */
export interface ServerInfo { name?: string; host: string; port: number; user: string; key?: string; /** 外观编号，见 machine/look.ts */ look?: number }
/** joined：在这个窗口里，不一定连着 */
export interface Place extends ServerInfo { id: string; label: string; look: number; joined: boolean }
/** hosts 是 ~/.ssh/config 里的 */
export interface PlaceList { here: { name: string; kind: string }; servers: Place[]; hosts: { id: string; look: number; joined: boolean }[] }
export interface KeyFile { path: string; name: string; from: string }
/** 试着连一次的结果：要先确认指纹，或者要密钥的口令；都没有就是连上了 */
export interface Tried { trust?: { key: string; print: string; changed: boolean }; passphrase?: boolean }

/** 正在传的一件。from、to 是哪台机器，空的是本机；out：拖到窗口外面去的；total 是 0 就是不知道一共多大 */
export interface Job { id: number; name: string; from: string; to: string; out: boolean; bytes: number; total: number }

/** 拖着目录树里的一行，往窗口外面拖到哪一步了，turn 是页面给这次编的号。out：出了窗口归系统管；back：又回来了；end：在外面放下了或者不拖了。
 *  macOS 的系统拖放收不回来，回到窗口里以后是 over：鼠标在 x、y；drop：在那里松手了 */
export interface DragNews { turn: number; state: 'out' | 'back' | 'end' | 'over' | 'drop'; x: number; y: number; copy: boolean }

/** 是哪台机器的，没有就是本机 */
type At<T> = T & { at?: string }

export interface Events {
  /** current 是上次在用的机器，workspace 是那台里的当前工作台；open 是从外面打开的文件夹 */
  shell: { selftest: string; started: number; current: string; workspace: string; agents: boolean; previewWidth: number; open?: At<{ path: string }>[] | null }
  /** current 是那台上次的当前工作台 */
  workspaces: At<{ list: string[]; current?: string }>
  state: { sessions: SessionState[]; machines: Machine[]; current: string; bar: boolean; /** 秘书开着没有；why 是没起来的原因 */ secretary?: { on: boolean; why: string }; doors?: Door[] }
  /** keep：断线后终端还在那头跑，sessions 是还开着的；fresh：那头是新起的，以前的终端都不在了 */
  ready: At<{ home: string; distro: string; keep?: boolean; fresh?: boolean; sessions?: Kept[] | null }>
  open: At<{ path: string }>
  /** 从托盘点了「连接服务器」 */
  places: object
  /** 从右下角入口点了「秘书」 */
  secretary: object
  /** 切到这台：命令行 --ssh 要的 */
  visit: At<object>
  /** 正在连的服务器到哪一步了 */
  'place-step': { step: 'login' | 'check' | 'install' | 'open' }
  /** 窗口刚从藏着变成打开，还是透明的，等页面画好第一帧 */
  enter: object
  /** 从资源管理器拖进来的文件，Windows 路径 */
  dropped: { files: string[] }
  drag: DragNews
  jobs: { list: Job[] }
  fs: At<{ path: string }>
  activate: { sid: number }
  /** 这里的 at 不是机器，是到这一段为止一共出了多少，接回时从这里补 */
  data: { sid: number; d: string; at?: number }
  /** 外壳自己开的终端：秘书、工人 */
  opened: At<{ sid: number; ws: string; cwd: string; role: Role }>
  exit: { sid: number; code: number }
  /** kept：终端还在那头跑着 */
  'bridge-exit': At<{ text?: string; kept?: boolean }>
  /** 后台做的事没做成 */
  tell: { title: string; text?: string }
  where: { main: boolean; dock: boolean; solid: boolean; x: number; y: number; w: number; h: number; left: number; top: number; focus: string; movedByUser: boolean }
}

export type Handler<K extends keyof Events> = (e: Events[K]) => void

/** 连接卡住时 close() 自己也会卡着，所以用它里面的 _closed：马上放手，停掉还没回应的请求 */
const dialer = (name: string): Dialer => ({
  dial: () => Stream(name) as WailsSocket,
  drop: (s) => {
    const socket = s as WailsSocket & { _closed?: (code: number, why: string, clean: boolean) => void }
    if (socket._closed) socket._closed(1006, '', false)
    else socket.close()
  },
})

export class Bridge {
  /** 和外壳断了有一会儿了，正在重连。发的东西都留着，接上再送 */
  down = false
  onDown = () => {}
  private wire: Wire
  private nextId = 1
  private waiting = new Map<number, PromiseWithResolvers<any> & { m: string; machine: string }>()
  private handlers = new Map<string, ((e: any) => void)[]>()

  constructor(name: 'main' | 'dock') {
    this.wire = new Wire(dialer(name))
    this.wire.onmessage = (msg) => this.receive(msg)
    this.wire.onDown = (down) => { this.down = down; this.onDown() }
    this.on('bridge-exit', ({ at = '' }) => this.abandon(at))
  }

  on<K extends keyof Events>(type: K, fn: Handler<K>) {
    this.handlers.set(type, [...(this.handlers.get(type) ?? []), fn])
  }

  /** machine 是发给哪台的，它断开时这个请求就算失败 */
  call<T>(m: string, args: object = {}, machine = ''): Promise<T> {
    const id = this.nextId++
    const p = Promise.withResolvers<T>()
    this.waiting.set(id, { ...p, m, machine })
    this.wire.send({ id, m, ...args })
    return p.promise
  }

  /** 不等回应 */
  send(m: string, args: object = {}) {
    this.wire.send({ m, ...args })
  }

  /** 连过几次，自测用 */
  get tries() { return this.wire.tries }

  /** 一台机器断开了，发给它的请求不会再有回应。管服务器的归外壳，断着的时候正要用 */
  abandon(machine: string) {
    for (const [id, p] of this.waiting) {
      if (p.machine !== machine || p.m.startsWith('place:')) continue
      this.waiting.delete(id)
      p.reject(new Error('连接已断开'))
    }
  }

  private receive(msg: any) {
    if (msg.t) return this.handlers.get(msg.t)?.forEach((fn) => fn(msg))
    const p = this.waiting.get(msg.id)
    this.waiting.delete(msg.id)
    if (msg.e !== undefined) p?.reject(new Error(msg.e))
    else p?.resolve(msg.r)
  }
}
