// 遥控浏览器的最小客户端（Chrome DevTools Protocol）
export class Cdp {
  private last = 0
  private waiting = new Map<number, { done: (result: any) => void; fail: (e: Error) => void }>()
  private listeners = new Map<string, (params: any) => void>()
  private socket: WebSocket

  private constructor(socket: WebSocket) {
    this.socket = socket
    socket.onmessage = (e) => {
      const m = JSON.parse(e.data as string)
      if (!m.id) return this.listeners.get(m.method)?.(m.params)
      const { done, fail } = this.waiting.get(m.id)!
      this.waiting.delete(m.id)
      if (m.error) fail(new Error(m.error.message))
      else done(m.result)
    }
  }

  static async connect(port: number) {
    for (let i = 0; i < 100; i++) {
      try {
        const pages = await (await fetch(`http://127.0.0.1:${port}/json`)).json() as { type: string; webSocketDebuggerUrl: string }[]
        const page = pages.find((p) => p.type === 'page')
        if (page) {
          const socket = new WebSocket(page.webSocketDebuggerUrl)
          await new Promise((done, fail) => { socket.onopen = done; socket.onerror = fail })
          return new Cdp(socket)
        }
      } catch { /* 还没起来 */ }
      await new Promise((done) => setTimeout(done, 200))
    }
    throw new Error(`连不上 127.0.0.1:${port}`)
  }

  on(event: string, fn: (params: any) => void) { this.listeners.set(event, fn) }

  send(method: string, params: object = {}): Promise<any> {
    const id = ++this.last
    this.socket.send(JSON.stringify({ id, method, params }))
    return new Promise((done, fail) => this.waiting.set(id, { done, fail }))
  }

  /** 在页面里算一个表达式 */
  async run<T = any>(expression: string): Promise<T> {
    const { result, exceptionDetails } = await this.send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true })
    if (exceptionDetails) throw new Error(exceptionDetails.exception?.description ?? exceptionDetails.text)
    return result.value
  }

  close() { this.socket.close() }
}
