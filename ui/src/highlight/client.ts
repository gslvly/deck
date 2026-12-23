// 页面这头：所有编辑框共用一个 Worker，第一个打开时才建；都关掉一会儿后整个结束，内存才还得回去
import type { Range } from './document.ts'
import type { Colors, Request } from './protocol.ts'

const IDLE = 10_000 // 换着看文件时不用每次重新载入语法

export interface Session {
  change(version: number, changes: unknown): void
  view(ranges: Range[], cursors?: number[], line?: number): void
  close(): void
}

export class Client {
  private worker: Worker | undefined
  private listeners = new Map<number, (colors: Colors) => void>()
  private timer = 0
  private last = 0
  private create: () => Worker

  constructor(create: () => Worker) {
    this.create = create
  }

  open(language: string, text: string, onColors: (colors: Colors) => void): Session {
    clearTimeout(this.timer)
    const worker = this.worker ??= this.start(), id = ++this.last
    const send = (r: Request) => worker.postMessage(r)
    this.listeners.set(id, onColors)
    send({ type: 'open', id, language, text })
    return {
      change: (version, changes) => send({ type: 'change', id, version, changes }),
      view: (ranges, cursors = [], line = 0) => send({ type: 'view', id, ranges, cursors, line }),
      close: () => {
        send({ type: 'close', id })
        this.listeners.delete(id)
        if (!this.listeners.size) this.timer = setTimeout(() => this.stop(), IDLE) as unknown as number
      },
    }
  }

  private start() {
    const worker = this.create()
    worker.onmessage = (e: MessageEvent<Colors>) => this.listeners.get(e.data.id)?.(e.data)
    // 多半是文件太大，内存用完了。开着的不再染，下次打开文件换个新的
    worker.onerror = (e) => {
      console.warn('染色的 Worker 出错', e.message)
      if (worker === this.worker) this.stop()
    }
    return worker
  }

  private stop() {
    this.worker?.terminate()
    this.worker = undefined
  }
}
