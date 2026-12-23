// 找配对的括号：先看语法树里同一层的兄弟，树说不清时才数字符，字符串和注释里的不算
import type { Node } from 'web-tree-sitter'
import { categoryIndex } from './theme.ts'

export const OPEN = '([{', CLOSE = ')]}'
const SCAN = 10_000 // 数字符最多数多远，和 CodeMirror 自带的一样

const TEXT = new Set(['string', 'escape', 'comment'].map(categoryIndex))
/** 这种颜色的是字符串、正则或注释 */
export const isText = (color: number) => TEXT.has(color)

export const kindOf = (ch: string) => Math.max(OPEN.indexOf(ch), CLOSE.indexOf(ch))

/** 给出配对的位置，同一层里没有就给 undefined */
export function sibling(leaf: Node, at: number, ch: string): number | undefined {
  const { parent, text } = leaf, kind = kindOf(ch), forward = OPEN.includes(ch), step = forward ? 1 : -1
  // 括号要在 ${、url( 这样的开头的最后，或者结尾的最前。{{、$(( 连着好几个，数一数是从里往外第几个
  const layer = forward ? leaf.endIndex - 1 - at : at - leaf.startIndex, run = ch.repeat(layer + 1)
  if (leaf.isNamed || leaf.childCount || !parent || !(forward ? text.endsWith(run) : text.startsWith(run))) return undefined
  const nodes = parent.children
  let depth = 0
  for (let k = nodes.findIndex((n) => n?.id === leaf.id) + step; k >= 0 && k < nodes.length; k += step) {
    const n = nodes[k]!
    if (n.isNamed || n.childCount || n.isMissing) continue
    const opens = n.text.endsWith(OPEN[kind]!), closes = n.text.startsWith(CLOSE[kind]!)
    if (!opens && !closes) continue
    if (opens === forward) depth++
    else if (depth) depth--
    else return n.endIndex - n.startIndex <= layer ? undefined : forward ? n.startIndex + layer : n.endIndex - 1 - layer
  }
  return undefined
}

/** colors 是从 from 开始每个字的颜色 */
export function count(text: string, colors: Uint8Array, start: number) {
  const forward = OPEN.includes(text[start]!), step = forward ? 1 : -1, kind = kindOf(text[start]!), inText = isText(colors[start]!)
  for (let i = start, depth = 0; i >= 0 && i < text.length; i += step) {
    const ch = text[i]!
    if (kindOf(ch) < 0 || isText(colors[i]!) !== inText) continue
    if (OPEN.includes(ch) === forward) depth++
    else if (!--depth) return kindOf(ch) === kind ? i : undefined
  }
  return undefined
}

/** 从 at 往括号的方向看哪一段 */
export const reach = (ch: string, at: number, length: number): [number, number] => (OPEN.includes(ch) ? [at, Math.min(length, at + SCAN)] : [Math.max(0, at - SCAN), at + 1])
