// 盯着磁盘上的目录。同一个目录可能在几棵树里都展开着，bridge 那边只登记一次
import type { Line } from './line'

export class DirWatch {
  private line: Line
  private dirs = new Map<string, Set<() => void>>()

  constructor(line: Line) {
    this.line = line
    line.on('fs', ({ path }) => this.notify(path))
  }

  add(path: string, fn: () => void) {
    const fns = this.dirs.get(path)
    if (fns) return void fns.add(fn)
    this.dirs.set(path, new Set([fn]))
    this.line.send('watch', { path })
  }

  remove(path: string, fn: () => void) {
    const fns = this.dirs.get(path)
    if (!fns?.delete(fn) || fns.size) return
    this.dirs.delete(path)
    this.line.send('unwatch', { path })
  }

  /** 收到磁盘变化：直接通知订阅者，不拆掉重挂 */
  private notify(path: string) {
    const fns = this.dirs.get(path)
    if (!fns) return
    for (const fn of [...fns]) fn()
  }

  /** 重新登记并通知。断线重连，或目录打不开后又恢复时用 */
  renew(path: string) {
    const fns = this.dirs.get(path)
    if (!fns) return
    this.line.send('unwatch', { path })
    this.line.send('watch', { path })
    for (const fn of [...fns]) fn()
  }

  /** 重新连上后，bridge 不记得以前登记过什么 */
  renewAll() {
    for (const path of [...this.dirs.keys()]) this.renew(path)
  }
}
