// 一段用同一种语言写的代码：留着语法树，改了只重算变的地方。整个文件是一层，里面嵌的每段别的语言各是一层
import type { Edit, Tree } from 'web-tree-sitter'
import type { Grammar } from './grammars.ts'
import { packName } from './languages.ts'
import { sibling } from './pairs.ts'
import type { Region } from './regions.ts'

/** 代码从哪读 */
export interface Source { length: number; slice(from: number, to: number): string }
export type Change = Omit<Edit, 'editPoint' | 'editRange'>
export interface Span { from: number; to: number; color: number }

/** 嵌在里面的一段。combined 的由好几块拼成，比如被别的代码隔开的模板 */
export interface Injection {
  language: string
  pieces: { from: number; to: number }[]
  /** 解析时前后补的字，让半截代码读得通，比如表达式外面的括号 */
  before: string
  after: string
  combined: number | undefined
}

const CHUNK = 4096

export class Layer {
  private tree: Tree
  readonly grammar: Grammar
  private source: Source

  constructor(grammar: Grammar, source: Source) {
    this.grammar = grammar
    this.source = source
    this.tree = this.parse(null)
  }

  /** changes 按顺序一笔笔算，每笔的位置都是前几笔改完之后的 */
  update(source: Source, changes: Change[]) {
    const old = this.tree
    this.source = source
    for (const c of changes) old.edit(c as Edit)
    this.tree = this.parse(old)
    old.delete()
  }

  /** 这一段里哪些词是什么颜色。外面的在前，里面的在后；同一个词写在后面的规则优先，照着顺序涂就对 */
  spans(from: number, to: number): Span[] {
    const { colors, colorOf } = this.grammar
    const found: (Span & { rule: number })[] = []
    for (const { name, node, patternIndex } of colors.captures(this.tree.rootNode, { startIndex: from, endIndex: to })) {
      const color = colorOf.get(name)
      if (color !== undefined) found.push({ from: node.startIndex, to: node.endIndex, color, rule: patternIndex })
    }
    return found.sort((a, b) => a.from - b.from || b.to - a.to || a.rule - b.rule)
  }

  /** 这一段里嵌了哪些别的语言 */
  injections(from: number, to: number): Injection[] {
    const query = this.grammar.injections
    if (!query) return []
    const single = new Map<string, Injection>(), combined = new Map<string, Injection>()
    // 拼起来的要看全文，才知道每一块
    const whole = query.setProperties.some((p) => p && 'injection.combined' in p)
    const range = whole ? {} : { startIndex: from, endIndex: to }
    // 查出来的先后看位置，不看规则，排一下才是“后面的优先”
    const matches = query.matches(this.tree.rootNode, range).sort((a, b) => a.patternIndex - b.patternIndex)
    for (const { captures, patternIndex, setProperties: set = {} } of matches) {
      const content = captures.find((c) => c.name === 'injection.content')?.node
      const language = packName(set['injection.language'] ?? captures.find((c) => c.name === 'injection.language')?.node.text ?? '')
      if (!content || !language) continue
      const piece = { from: content.startIndex, to: content.endIndex }
      const isCombined = 'injection.combined' in set
      const seen = isCombined ? combined.get(language + patternIndex) : undefined
      if (seen) { seen.pieces.push(piece); continue }
      const injection = {
        language, pieces: [piece], before: set['injection.before'] ?? '', after: set['injection.after'] ?? '', combined: isCombined ? patternIndex : undefined,
      }
      if (isCombined) combined.set(language + patternIndex, injection)
      else if (piece.from < to && piece.to > from) single.set(`${piece.from}:${piece.to}`, injection)
    }
    return [...single.values(), ...combined.values()]
  }

  /** 这一段里打字规则不一样的地方 */
  regions(from: number, to: number): Region[] {
    return this.grammar.regions?.captures(this.tree.rootNode, { startIndex: from, endIndex: to }).map(({ name, node }) => ({ from: node.startIndex, to: node.endIndex, language: name })) ?? []
  }

  /** at 处的括号和谁配对，树上看不出来给 undefined */
  partner(at: number) {
    const leaf = this.tree.rootNode.descendantForIndex(at, at + 1)
    return leaf ? sibling(leaf, at, this.read(at, at + 1)) : undefined
  }

  read(from: number, to: number) { return this.source.slice(from, to) }

  get hasError() { return this.tree.rootNode.hasError }

  /** 测试用：整棵树写成字 */
  toString() { return this.tree.rootNode.toString() }

  destroy() { this.tree.delete() }

  private parse(old: Tree | null) {
    const { source } = this
    // 解析和查规则都会来零零碎碎地读，一次取一块备着。只剩最后一个字就换一块，它可能是半个表情
    let start = 0, block = ''
    return this.grammar.parser.parse((i) => {
      if (i < start || i >= start + block.length - 1) block = source.slice(start = i, i + CHUNK)
      return block.slice(i - start)
    }, old)!
  }
}
