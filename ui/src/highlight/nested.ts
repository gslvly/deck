// 一层代码，连同嵌在里面的各层。里面的看到才解析，留着给下次用；太多了先扔最久没用的
import type { Grammar, Grammars } from './grammars.ts'
import { Layer, type Change, type Injection, type Source } from './layer.ts'
import type { Region } from './regions.ts'

const KEEP = 200

interface Child { language: string; from: number; combined: number | undefined; text: string; code: Nested }

export class Nested {
  private layer: Layer
  private children: Child[] = []
  private grammars: Grammars

  constructor(grammars: Grammars, grammar: Grammar, source: Source) {
    this.grammars = grammars
    this.layer = new Layer(grammar, source)
  }

  update(source: Source, changes: Change[]) {
    this.layer.update(source, changes)
    for (const child of this.children) for (const c of changes) child.from = moved(child.from, c)
  }

  /** 把 from 到 to 的颜色涂进 out；out 的第 0 格对应 from。路过的别的语言记进 regions，外面的在前 */
  paint(from: number, to: number, out: Uint8Array, regions: Region[] = []) {
    regions.push(...this.layer.regions(from, to))
    for (const s of this.layer.spans(from, to)) if (s.to > from && s.from < to) out.fill(s.color, Math.max(0, s.from - from), Math.min(to, s.to) - from)
    for (const injection of this.layer.injections(from, to)) {
      const child = this.child(injection)
      let at = injection.before.length
      for (const p of injection.pieces) {
        const a = Math.max(from, p.from), b = Math.min(to, p.to)
        if (a < b) {
          const inside: Region[] = [], shift = p.from - at
          child?.code.paint(a - shift, b - shift, out.subarray(a - from, b - from), inside)
          regions.push({ from: p.from, to: p.to, language: injection.language })
          for (const r of inside) regions.push({ from: Math.max(p.from, r.from + shift), to: Math.min(p.to, r.to + shift), language: r.language })
        }
        at += p.to - p.from
      }
    }
    while (this.children.length > KEEP) this.children.shift()!.code.destroy()
  }

  /** 同 Layer.partner，在别的语言里就问那一层 */
  partner(at: number): number | undefined {
    for (const injection of this.layer.injections(at, at + 1)) {
      let start = injection.before.length
      const places = injection.pieces.map((p) => { const place = { ...p, start }; start += p.to - p.from; return place })
      const here = places.find((p) => p.from <= at && at < p.to), child = here && this.child(injection)
      if (!child) continue
      const found = child.code.partner(at - here.from + here.start)
      if (found === undefined) return undefined
      const there = places.find((p) => p.start <= found && found < p.start + p.to - p.from)
      return there && found - there.start + there.from
    }
    return this.layer.partner(at)
  }

  /** 自己或里面哪层有语法错误 */
  get hasError(): boolean { return this.layer.hasError || this.children.some((c) => c.code.hasError) }

  /** 测试用：自己和里面各层的树 */
  dump(): string { return [this.layer.toString(), ...this.children.map((c) => `${c.language}@${c.from} ${c.code.dump()}`).sort()].join('\n') }

  destroy() {
    this.layer.destroy()
    for (const c of this.children) c.code.destroy()
  }

  private child({ language, pieces, before, after, combined }: Injection) {
    const grammar = this.grammars.get(language)
    if (!grammar) return undefined
    const from = combined === undefined ? pieces[0]!.from : 0
    const text = before + pieces.map((p) => this.layer.read(p.from, p.to)).join('') + after
    const i = this.children.findIndex((c) => c.language === language && c.combined === combined && c.from === from)
    const child = i < 0 ? { language, from, combined, text, code: new Nested(this.grammars, grammar, text) } : this.children.splice(i, 1)[0]!
    if (child.text !== text) child.code.update(text, [difference(child.text, text)])
    child.text = text
    this.children.push(child)
    return child
  }
}

/** 改过之后这个位置挪到哪 */
function moved(pos: number, { startIndex, oldEndIndex, newEndIndex }: Change) {
  return pos <= startIndex ? pos : pos >= oldEndIndex ? pos + newEndIndex - oldEndIndex : startIndex
}

/** 掐掉头尾一样的，中间算一笔改动 */
export function difference(a: string, b: string): Change {
  const most = Math.min(a.length, b.length)
  let start = 0, end = 0
  while (start < most && a.charCodeAt(start) === b.charCodeAt(start)) start++
  while (end < most - start && a.charCodeAt(a.length - 1 - end) === b.charCodeAt(b.length - 1 - end)) end++
  // 别把一个表情拆成两半，拆开了解析会错
  if (start && isHigh(a, start - 1)) start--
  if (end && isHigh(a, a.length - end - 1)) end--
  const oldEnd = a.length - end, newEnd = b.length - end, head = pointAfter(a, 0, start, { row: 0, column: 0 })
  return {
    startIndex: start, oldEndIndex: oldEnd, newEndIndex: newEnd,
    startPosition: head, oldEndPosition: pointAfter(a, start, oldEnd, head), newEndPosition: pointAfter(b, start, newEnd, head),
  }
}

const isHigh = (text: string, i: number) => (text.charCodeAt(i) & 0xfc00) === 0xd800

/** 从 from（在第几行第几列已知）走到 to，到了第几行第几列 */
function pointAfter(text: string, from: number, to: number, { row, column }: { row: number; column: number }) {
  let line = from - column
  for (let i = text.indexOf('\n', from); i >= 0 && i < to; i = text.indexOf('\n', i + 1)) { row++; line = i + 1 }
  return { row, column: to - line }
}
