// 页面到外壳的线。底下的连接请求出错一次就永久关掉，一直没回应也不会说，所以在上面再加一层：每条前面带编号，对方说收到了才扔；
// 断开、漏了或者几秒没回应就重连，两边从对方收到的地方接着发，不漏、不重、不乱。编号 0 的是对账用的。外壳那头是 wire.go

/** 底下的一次连接 */
export interface Socket {
  onopen: ((e: any) => void) | null
  onmessage: ((e: any) => void) | null
  onclose: ((e: any) => void) | null
  send(line: string): void
}
export interface Dialer {
  dial(): Socket
  /** 扔掉一个连接，它可能正卡着，不能等它自己收尾 */
  drop(socket: Socket): void
}

const TICK = 1000
/** 这么多秒没回应就重连；有大东西在发时，每 1 MB 多等一秒 */
const PATIENCE = 5
/** 这么多秒没收到东西就问一声 */
const QUIET = 5
/** 收到东西后隔一会儿再说，不和按键抢路 */
const SOON = 200
/** 断了这么久还没接上，才告诉用户 */
const NOTICE = 1500
const SLOWEST = 3000

const decoder = new TextDecoder()

export class Wire {
  onmessage = (_msg: any) => {}
  /** 断了有一会儿了，或者又接上了 */
  onDown = (_down: boolean) => {}
  /** 第几次连 */
  tries = 0

  private dialer: Dialer
  /** 这个页面的名字，刷新后会变。外壳靠它认出是接着用，还是新开的 */
  private page = `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`
  private socket?: Socket
  /** 外壳认出来了，可以发了 */
  private ready = false
  /** 外壳还没说收到的，first 是第一条的编号 */
  private lines: string[] = []
  private first = 1
  private got = 0
  private telling?: ReturnType<typeof setTimeout>

  private stuck = 0 // 等回应等了几秒
  private quiet = 0 // 几秒没收到东西
  private pinging = false
  private failures = 0 // 接连断了几次
  private lost?: { at: number; why: string; notice: ReturnType<typeof setTimeout>; told: boolean }

  constructor(dialer: Dialer) {
    this.dialer = dialer
    this.connect()
    setInterval(() => this.tick(), TICK)
  }

  /** 断着时先留着，接上再发 */
  send(msg: object) {
    this.lines.push(JSON.stringify(msg))
    if (this.ready) this.post(this.lines.length - 1)
  }

  private post(i: number) { this.socket!.send(`${this.first + i} ${this.lines[i]}`) }
  private say(note: object) { this.socket!.send(`0 ${JSON.stringify({ got: this.got, ...note })}`) }

  private connect() {
    this.tries++
    const s = this.socket = this.dialer.dial(), { lost } = this
    s.onopen = () => this.say({ page: this.page, try: this.tries, why: lost?.why, away: lost && Date.now() - lost.at })
    s.onmessage = (e) => this.receive(e.data)
    s.onclose = (e) => this.retry(e.reason || '连接被关掉了')
  }

  private receive(raw: ArrayBuffer | string) {
    const line = typeof raw === 'string' ? raw : decoder.decode(raw), cut = line.indexOf(' '), n = Number(line.slice(0, cut))
    this.quiet = 0
    if (n === 0) return this.settle(JSON.parse(line.slice(cut)))
    if (n <= this.got) return // 补发重了
    if (n !== this.got + 1) return this.retry(`漏了：该是第 ${this.got + 1} 条，来的是第 ${n} 条`)
    this.got = n
    this.telling ??= setTimeout(() => { this.telling = undefined; if (this.ready) this.say({}) }, SOON)
    this.onmessage(JSON.parse(line.slice(cut)))
  }

  /** 对账：got 是外壳收到第几条了，sent 是它这条之前发到第几条了 */
  private settle({ got, sent }: { got: number; sent: number }) {
    const n = got - this.first + 1
    if (n > 0) {
      this.lines.splice(0, n)
      this.first = got + 1
    }
    if (n > 0 || this.pinging) this.stuck = 0
    if (n > 0 && this.ready) this.failures = 0 // 接上以后真的能用，不算刚接上时补报的
    this.pinging = false
    if (!this.ready) this.joined()
    if (sent > this.got) this.retry(`漏了：外壳发到第 ${sent} 条，只收到第 ${this.got} 条`)
  }

  private joined() {
    this.ready = true
    this.stuck = this.quiet = 0
    this.lines.forEach((_, i) => this.post(i))
    if (!this.lost) return
    clearTimeout(this.lost.notice)
    const { told } = this.lost
    this.lost = undefined
    if (told) this.onDown(false)
  }

  private tick() {
    if (!this.socket) return // 正等着重连
    if (!this.ready || this.lines.length || this.pinging) {
      const big = Math.floor(this.lines.reduce((sum, l) => sum + l.length, 0) / 1e6)
      if (++this.stuck >= PATIENCE + big) this.retry(this.ready ? '几秒没回应' : '连不上：几秒没回应')
      return
    }
    this.stuck = this.failures = 0
    if (++this.quiet < QUIET) return
    this.pinging = true
    this.say({ ping: true })
  }

  private retry(why: string) {
    const s = this.socket
    if (!s) return
    s.onopen = s.onmessage = s.onclose = null
    this.socket = undefined
    this.ready = this.pinging = false
    this.stuck = this.quiet = 0
    this.dialer.drop(s)
    this.lost ??= { at: Date.now(), why: '', told: false, notice: setTimeout(() => { this.lost!.told = true; this.onDown(true) }, NOTICE) }
    if (!this.lost.why.includes(why)) this.lost.why += this.lost.why ? `；${why}` : why
    // 不马上连：Wails 要先把旧的那个取数据的请求收掉，不然新连接的回应会被它领走
    setTimeout(() => this.connect(), Math.min(100 * 2 ** this.failures++, SLOWEST))
  }
}
