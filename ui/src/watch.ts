// 盯着磁盘上的目录。同一个目录可能在几棵树里都展开着，bridge 那边只登记一次
import type { Bridge } from './bridge'

export class DirWatch {
  private dirs = new Map<string, Set<() => void>>()

  constructor(private bridge: Bridge) {
    bridge.on('fs', ({ path }) => this.renew(path))
  }

  add(path: string, fn: () => void) {
    const fns = this.dirs.get(path)
    if (fns) return void fns.add(fn)
    this.dirs.set(path, new Set([fn]))
    this.bridge.send('watch', { path })
  }

  remove(path: string, fn: () => void) {
    const fns = this.dirs.get(path)
    if (!fns?.delete(fn) || fns.size) return
    this.dirs.delete(path)
    this.bridge.send('unwatch', { path })
  }

  /** 重新登记并通知。目录删掉又建回来时，原来的登记已经失效 */
  renew(path: string) {
    const fns = this.dirs.get(path)
    if (!fns) return
    this.bridge.send('unwatch', { path })
    this.bridge.send('watch', { path })
    for (const fn of [...fns]) fn()
  }

  /** WSL 重新连上后，新的 bridge 什么都不知道 */
  renewAll() {
    for (const path of [...this.dirs.keys()]) this.renew(path)
  }
}
