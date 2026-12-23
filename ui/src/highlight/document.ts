// 一个打开的文件：跟着改动更新语法树，要哪几段的颜色就给哪几段
import { ChangeSet, Text } from '@codemirror/state'
import type { Grammars } from './grammars.ts'
import type { Change, Source } from './layer.ts'
import { Nested } from './nested.ts'
import { count, kindOf, reach } from './pairs.ts'
import type { Region } from './regions.ts'
import { SYMBOL, TEXT } from './theme.ts'

export interface Range { from: number; to: number }

export class Document {
  private code: Nested | undefined
  private waiting: Change[] = []
  private grammars: Grammars
  private language: string
  private text: Text

  constructor(grammars: Grammars, language: string, text: Text) {
    this.grammars = grammars
    this.language = language
    this.text = text
  }

  /** 先记下，要颜色时再一起解析 */
  change(changes: ChangeSet) {
    const before = this.text, after = this.text = changes.apply(before)
    if (!this.code) return
    changes.iterChanges((fromA, toA, fromB, toB) => {
      // 按从前到后的顺序一笔笔改，这一笔开头的位置就是新文件里的位置
      const start = pointAt(after, fromB), first = before.lineAt(fromA), last = before.lineAt(toA)
      const rows = last.number - first.number
      this.waiting.push({
        startIndex: fromB, oldEndIndex: fromB + toA - fromA, newEndIndex: toB, startPosition: start,
        oldEndPosition: rows ? { row: start.row + rows, column: toA - last.from } : { row: start.row, column: start.column + toA - fromA },
        newEndPosition: pointAt(after, toB),
      })
    }, true)
  }

  /** 每三个数一项：从哪、到哪、什么颜色。语法还没载入时给 undefined。这几段里嵌着的别的语言记进 regions */
  colors(ranges: readonly Range[], regions: Region[] = []): Uint32Array<ArrayBuffer> | undefined {
    const code = this.parsed()
    if (!code) return undefined
    const runs: number[] = [], { text } = this
    for (const { from, to } of ranges) {
      const out = new Uint8Array(to - from)
      code.paint(from, to, out, regions)
      dim(out, text.sliceString(from, to))
      for (let i = 0, start = 0; i < out.length; start = i) {
        while (i < out.length && out[i] === out[start]) i++
        if (out[start]) runs.push(from + start, from + i, out[start]!)
      }
    }
    return new Uint32Array(runs)
  }

  /** 光标旁边的括号和它配对的那个：先看光标前面的字，再看后面的 */
  pair(cursor: number): [number, number] | undefined {
    const code = this.parsed(), { text } = this, at = [cursor - 1, cursor].find((i) => i >= 0 && kindOf(text.sliceString(i, i + 1)) >= 0)
    if (!code || at === undefined) return undefined
    let found = code.partner(at)
    if (found === undefined) {
      const [from, to] = reach(text.sliceString(at, at + 1), at, text.length), colors = new Uint8Array(to - from)
      code.paint(from, to, colors)
      const i = count(text.sliceString(from, to), colors, at - from)
      if (i === undefined) return undefined
      found = from + i
      // 数到的那个在树上另有配对，就是数错了，比如 shell 里 case 的 a)
      const other = code.partner(found)
      if (other !== undefined && other !== at) return undefined
    }
    return [at, found]
  }

  /** 有语法错误时，增量算的和从头算的偶尔猜得不一样。停手后扔掉重来，颜色就只看内容，不看是怎么改成的。没错就不用，给 false */
  settle() {
    if (!this.code?.hasError) return false
    this.destroy()
    this.waiting = []
    return true
  }

  /** 测试用：现在的语法树 */
  dump() { return this.parsed()?.dump() }

  destroy() {
    this.code?.destroy()
    this.code = undefined
  }

  private parsed() {
    const grammar = this.grammars.get(this.language), { text } = this
    if (!grammar) return undefined
    const source: Source = { length: text.length, slice: (from, to) => text.sliceString(from, to) }
    if (!this.code) this.code = new Nested(this.grammars, grammar, source)
    else if (this.waiting.length) this.code.update(source, this.waiting)
    this.waiting = []
    return this.code
  }
}

/** 哪种语言的标点都一样处理：没有分类的变暗，普通字里的不动 */
function dim(out: Uint8Array, text: string) {
  for (let i = 0; i < out.length; i++) {
    if (out[i] === TEXT) out[i] = 0
    else if (!out[i] && isSymbol(text.charCodeAt(i))) out[i] = SYMBOL
  }
}

/** ASCII 里除了字母、数字、空白和 $ _ 的 */
const isSymbol = (c: number) => c > 32 && c < 127 && c !== 36 && c !== 95 && !(c > 47 && c < 58) && !((c | 32) > 96 && (c | 32) < 123)

function pointAt(text: Text, pos: number) {
  const line = text.lineAt(pos)
  return { row: line.number - 1, column: pos - line.from }
}
