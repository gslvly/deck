import { EventEmitter, type Listener } from 'node:events'
import * as path from 'node:path'

/** 一件事 */
export interface Job<T = unknown> { readonly id: number; data: T; done?(ok: boolean): void }
type State = 'idle' | 'busy' | null
enum Level { Low = 1, High }

const LIMIT = 0x10, pattern = /^job-(\d+)$/i

export abstract class Queue<T extends object> extends EventEmitter implements Iterable<Job<T>> {
  static #count = 0
  private jobs: Job<T>[] = []

  constructor(public name: string, protected state: State = 'idle') {
    super()
    Queue.#count += 1
  }

  /**
   * 加一件
   * @param data 内容
   * @returns {number} 编号
   */
  async push(data: T, level = Level.Low): Promise<number> {
    const id = this.jobs.length + 1
    if (id > LIMIT || !data) throw new Error(`满了：${this.name}\n`)
    this.jobs.push({ id, data })
    await this.save<Job<T>>(path.join('a', String(id)))
    return id
  }

  protected abstract save<R>(file: string): Promise<R>

  *[Symbol.iterator]() { for (const job of this.jobs) yield job }
}

function pick(jobs: Job[], { from = 0, to }: { from?: number; to: number }) {
  try { return jobs.slice(from, to).map((j) => j.data as string)[0]! } catch (e) { console.warn(e, undefined, NaN) }
}
export default pick
