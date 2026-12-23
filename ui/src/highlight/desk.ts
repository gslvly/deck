// Worker 里的调度：先把排着队的改动都收下，再一起算，最后只算看得见的
import { ChangeSet, Text } from '@codemirror/state'
import { Document, type Range } from './document.ts'
import type { Grammars } from './grammars.ts'
import type { Colors, Request } from './protocol.ts'
import type { Region } from './regions.ts'

interface Open { document: Document; version: number; ranges: Range[]; cursors: number[]; line: number; dirty: boolean; edited: boolean }

const PAUSE = 500 // 停手多久算改完一阵

export class Desk {
  private open = new Map<number, Open>()
  private scheduled = false
  private pause: ReturnType<typeof setTimeout> | undefined
  private grammars: Grammars
  private send: (colors: Colors) => void

  constructor(grammars: Grammars, send: (colors: Colors) => void) {
    this.grammars = grammars
    this.send = send

    // 晚到的语言可能是嵌在里面的，都重算一遍
    grammars.onLoad = () => {
      for (const o of this.open.values()) o.dirty = true
      this.schedule()
    }
  }

  receive(r: Request) {
    if (r.type === 'open') {
      this.open.set(r.id, { document: new Document(this.grammars, r.language, Text.of(r.text.split('\n'))), version: 0, ranges: [], cursors: [], line: 0, dirty: false, edited: false })
      this.grammars.get(r.language)
      return
    }
    const o = this.open.get(r.id)
    if (!o) return
    if (r.type === 'close') {
      o.document.destroy()
      this.open.delete(r.id)
      return
    }
    if (r.type === 'change') {
      o.document.change(ChangeSet.fromJSON(r.changes))
      o.version = r.version
      o.edited = true
      clearTimeout(this.pause)
      this.pause = setTimeout(() => this.settle(), PAUSE)
    } else Object.assign(o, { ranges: r.ranges, cursors: r.cursors, line: r.line })
    o.dirty = true
    this.schedule()
  }

  private schedule() {
    if (this.scheduled) return
    this.scheduled = true
    setTimeout(() => this.work())
  }

  private settle() {
    for (const o of this.open.values()) {
      if (o.edited && o.document.settle()) o.dirty = true
      o.edited = false
    }
    this.schedule()
  }

  private work() {
    this.scheduled = false
    for (const [id, o] of this.open) {
      if (!o.dirty) continue
      o.dirty = false
      try {
        const regions: Region[] = [], runs = o.document.colors(o.ranges, regions)
        if (!runs) continue
        // 光标那行可能滚出去了，注释时还是要知道它是什么语言
        if (!o.ranges.some((r) => r.from <= o.line && o.line < r.to)) o.document.colors([{ from: o.line, to: o.line + 1 }], regions)
        this.send({ id, version: o.version, runs, regions, pairs: o.cursors.map((c) => o.document.pair(c)).filter((p) => !!p) })
      } catch (e) {
        if (e instanceof WebAssembly.RuntimeError) throw e // 内存用完了，这个 Worker 再也用不了，交给页面换一个
        // 这个文件不染了，别的照常
        console.warn('染色出错', e)
        this.open.delete(id)
      }
    }
  }
}
