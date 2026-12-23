// 把一份 Markdown 切成一小段一小段，每段能单独排版，只记从哪到哪。语法树看完就扔，不然比原文大几十倍
import type { Env, StateBlock, Token } from 'markdown-it'
import { parser } from './render.ts'

export interface Part {
  /** code 是拆开的代码块，plain 是大到没法排版的，原样显示 */
  kind: 'blocks' | 'list' | 'table' | 'code' | 'plain'
  from: number
  to: number
  lines: number
  /** 接着上一段，中间不留空 */
  more?: boolean
  /** list：项和项之间空着行；第一项的编号 */
  loose?: boolean
  start?: number
  /** table：表头在哪 */
  head?: [number, number]
  /** code：每行要去掉几格缩进 */
  indent?: number
}

export interface Outline {
  parts: Part[]
  references: NonNullable<Env['references']>
  /** 每个标题在第几段、叫什么，按先后顺序 */
  anchors: { part: number; id: string }[]
}

const LIMITS = {
  small: 2000, // 小块凑到这么多字算一段
  large: 8000, // 一块超过这么多字就拆
  huge: 100_000, // 拆不开又超过这么多的，不排版
}

const md = parser()
// 每到一块的开头，前面的都已经完整了
md.block.ruler.before('table', 'finished', (state) => {
  if (state.level === 0 && state.tokens.length) (state.env as unknown as { cutter: Cutter }).cutter.take(state)
  return false
})

export function outline(source: string, limits = LIMITS): Outline {
  const text = source.replaceAll('\0', '\uFFFD'), cutter = new Cutter(limits)
  const env = { references: {}, cutter }
  const state = new md.block.State(text, md, env, [])
  md.block.tokenize(state, 0, state.lineMax)
  cutter.take(state)
  // 链接的地址可能写在最后，这时才知道标题里哪些是链接
  const seen = new Map<string, number>()
  const anchors = cutter.headings.map(({ part, source }) => {
    const id = slug(plainText(md.parseInline(source, env)[0]?.children ?? [])), n = seen.get(id) ?? 0
    seen.set(id, n + 1)
    return { part, id: n ? `${id}-${n}` : id }
  })
  return { parts: cutter.parts, references: env.references, anchors }
}

const slug = (s: string) => s.trim().toLowerCase().replace(/[^\p{L}\p{N}\p{M}_\- ]/gu, '').replace(/ /g, '-')
const plainText = (tokens: Token[]) => tokens.map((t) => (t.type === 'image' ? '' : t.type.endsWith('break') ? '\n' : t.content)).join('')

class Cutter {
  readonly parts: Part[] = []
  readonly headings: { part: number; source: string }[] = []
  private state!: StateBlock
  private definitions = new Definitions()
  private limits: typeof LIMITS

  constructor(limits: typeof LIMITS) { this.limits = limits }

  take(state: StateBlock) {
    this.state = state
    const { tokens } = state
    for (let i = 0; i < tokens.length;) {
      let next = i + 1
      if (tokens[i]!.nesting === 1) while (tokens[next++]!.level !== 0 || tokens[next - 1]!.nesting !== -1);
      this.block(tokens.slice(i, next))
      i = next
    }
    tokens.length = 0
  }

  private block(tokens: Token[]) {
    const first = tokens[0]!, line = this.definitions.start(first)
    if (line === undefined) return
    const [start, end] = first.map!, count = this.parts.length
    if (this.at(end) - this.at(line) <= this.limits.large) this.join(line, end)
    else if (first.type.endsWith('list_open')) this.list(tokens, end)
    else if (first.type === 'table_open') this.rows(tokens, start, end)
    else if (first.type === 'blockquote_open') this.pieces('blocks', starts(tokens, () => true), end)
    else if (first.type === 'fence') this.code(start + 1, first, this.state.sCount[start]!)
    else if (first.type === 'code_block') this.code(start, first, 4)
    else if (!(first.type === 'html_block' && /^\s*<!--[\s\S]*-->\s*$/.test(first.content))) this.add('blocks', line, end)
    this.collect(tokens, Math.min(count, this.parts.length - 1))
  }

  /** 小块接在上一段后面，凑够了再起新的一段 */
  private join(line: number, end: number) {
    const last = this.parts.at(-1), to = this.at(end)
    if (last?.kind !== 'blocks' || last.to - last.from >= this.limits.small || to - last.from > this.limits.large) return this.add('blocks', line, end)
    last.lines += end - line
    last.to = to
  }

  private list(tokens: Token[], end: number) {
    const loose = tokens.some((t) => t.level === 2 && t.type === 'paragraph_open' && !t.hidden)
    const ordered = tokens[0]!.type === 'ordered_list_open', first = Number(tokens[0]!.attrGet('start') ?? 1)
    this.pieces('list', starts(tokens, (t) => t.type === 'list_item_open'), end, (i) => ({ loose, ...(ordered && { start: first + i }) }))
  }

  private rows(tokens: Token[], start: number, end: number) {
    const head: [number, number] = [this.at(start), this.at(start + 2)]
    const lines = tokens.filter((t) => t.type === 'tr_open' && t.map![0] > start).map((t) => t.map![0])
    if (lines.length) this.pieces('table', lines, end, () => ({ head }))
    else this.add('blocks', start, end)
  }

  /** 从 starts 里的行切开，够一段就切。more 给第几个开头的那段补上要记的 */
  private pieces(kind: Part['kind'], starts: number[], end: number, more: (i: number) => Partial<Part> = () => ({})) {
    for (let i = 0, next = 1, continued = false; i < starts.length; i = next++, continued = true) {
      const size = () => this.at(starts[next] ?? end) - this.at(starts[i]!)
      while (next < starts.length && size() < this.limits.small) next++
      this.add(kind, starts[i]!, starts[next] ?? end, { ...more(i), ...(continued && { more: true }) })
    }
  }

  private code(line: number, { content }: Token, indent: number) {
    let count = !content || content.endsWith('\n') ? 0 : 1
    for (let i = content.indexOf('\n'); i >= 0; i = content.indexOf('\n', i + 1)) count++
    this.lines('code', this.at(line), this.at(Math.min(line + count, this.state.lineMax)), indent)
  }

  private add(kind: Part['kind'], line: number, end: number, more: Partial<Part> = {}) {
    const from = this.at(line), to = this.at(end)
    if (to - from > this.limits.huge) return this.lines('plain', from, to)
    this.parts.push({ kind, from, to, lines: end - line, ...more })
  }

  /** 按行切，一行太长就从中间切 */
  private lines(kind: 'code' | 'plain', from: number, to: number, indent = 0) {
    const { src } = this.state
    for (let more = false; from < to; more = true) {
      let end = Math.min(to, from + this.limits.large), lines = 1
      if (end < to) {
        const newline = src.lastIndexOf('\n', end - 1)
        if (newline > from) end = newline + 1
        else if ((src.charCodeAt(end) & 0xfc00) === 0xdc00) end-- // 别把一个表情切成两半
      }
      for (let i = src.indexOf('\n', from); i >= 0 && i < end - 1; i = src.indexOf('\n', i + 1)) lines++
      this.parts.push({ kind, from, to: end, lines, ...(indent && { indent }), ...(more && { more }) })
      from = end
    }
  }

  private collect(tokens: Token[], part: number) {
    tokens.forEach((t, i) => {
      if (t.type !== 'heading_open') return
      const at = this.at(t.map![0])
      while (part < this.parts.length - 1 && this.parts[part]!.to <= at) part++
      if (this.parts[part]!.kind !== 'plain') this.headings.push({ part, source: tokens[i + 1]!.content })
    })
  }

  private at(line: number) { return this.state.bMarks[line]! }
}

/** 里面一层每块从第几行开始 */
function starts(tokens: Token[], ok: (t: Token) => boolean) {
  const definitions = new Definitions()
  return tokens.filter((t) => t.level === 1 && t.nesting >= 0 && ok(t)).map((t) => definitions.start(t)).filter((line) => line !== undefined)
}

/** `[名字]: 地址` 自己不显示，但会影响紧挨在下面的那块怎么读，切的时候要带上 */
class Definitions {
  private from = -1
  private to = -1

  /** 这一块从第几行切。是地址就先记着 */
  start({ type, map }: Token) {
    const [from, to] = map!, first = from === this.to ? this.from : from
    if (type !== 'reference_definition') return first
    this.from = first
    this.to = to
  }
}
