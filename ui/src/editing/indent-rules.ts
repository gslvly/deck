// 回车、打 } 时这一行缩进多少：跟着上一行，开括号后多一层，闭括号对齐开它的那行。当场看文字算，不等 Worker
import { getIndentation, getIndentUnit, IndentContext, indentService, indentString } from '@codemirror/language'
import { countColumn, EditorSelection, type EditorState, type StateCommand } from '@codemirror/state'
import { keymap } from '@codemirror/view'
import { textAt, type Context, type Place } from './context.ts'
import { Statements, type Row } from './statements.ts'
import { betweenTags, jsxOpens, tagLine } from './tags.ts'

const FAR = 200
/** 圆括号里这样结尾的不再多缩一层 */
const BINARY = /(?:[-+*/%|&^]|\?\?|\b(?:and|or))$/

class Indenter {
  private context: Context
  private state: EditorState
  private unit: number
  private place: Place
  private statements: Statements

  constructor(context: Context, state: EditorState, pos: number) {
    this.context = context
    this.state = state
    this.unit = getIndentUnit(state)
    this.place = context.at(state, pos)
    this.statements = new Statements(context, state, this.place)
  }

  /** after 是这一行要放的字；current 是这一行现在的缩进，回车时没有。给 null 是照抄上一行 */
  at(pos: number, after: string, current: number | undefined): number | null {
    const here = this.state.doc.lineAt(pos), now = this.context.read(this.state, here, pos, this.place)
    if (this.place.rules.plain || this.inText(pos) || now.quote || now.comment === 'block' || (now.comment && after)) return null
    const previous = this.statements.previous(pos)
    if (!previous) return null
    // 上面那行是别的语言的，按那种算：<script> 后面的第一行，<?php 前面是标签
    const { from } = this.place, above = this.context.at(this.state, previous.to - 1)
    if ((from > previous.line.from && !this.state.sliceDoc(from, previous.to).trim()) || (above.rules.markup && above.language !== this.place.language)) {
      this.place = from > previous.line.from ? this.context.at(this.state, from - 1) : above
      this.statements = new Statements(this.context, this.state, this.place)
    }
    const { rules } = this.place
    if (rules.markup) return this.markup(previous, after, current)

    if (/^[)\]}]/.test(after) && !(current === undefined && this.waiting(pos, previous))) return this.opener(pos) ?? null
    if (rules.labels !== undefined && /^(case\b|default\s*:|default$)/.test(after)) {
      const column = this.label(pos, previous, rules.labels)
      if (column !== undefined) return column
    }
    if (rules.closes?.test(after) && rules.peers) return this.peer(previous, after, current)
    const next = this.after(previous, after, current)
    if (!rules.closes?.test(after) && !(rules.jsx && after.startsWith('</'))) return next
    // 只往回退；用户已经退得更多就不动
    return Math.max(0, Math.min(next - this.unit, current ?? Infinity))
  }

  /** 在跨行的字符串、注释里。yaml 的 | 和 > 后面不算，文字从下一行才开始；续行的 \ 也不算 */
  private inText(pos: number) {
    const text = textAt(this.state, pos)
    return !!text && !/^(?:[|>][-+\d]*|\\)$/.test(this.state.sliceDoc(text.from, pos))
  }

  /** 前面最近没关的括号，它那一句从哪一列开始 */
  private opener(pos: number) {
    const at = this.context.opener(this.state, pos, this.place)
    return at === undefined ? undefined : this.statements.block(this.statements.piece({ line: this.state.doc.lineAt(at), to: at }))
  }

  /** case 对齐同一个括号里上一个 case，没有就按习惯 */
  private label(pos: number, previous: Row, deeper: number) {
    const { state, context, place, statements } = this, opener = context.opener(state, pos, place)
    if (opener === undefined) return undefined
    for (let row: Row | undefined = previous; row && row.line.from > opener; row = statements.previous(row.line.from)) {
      if (/^\s*(?:case|default)\b/.test(row.line.text) && context.opener(state, row.line.from, place) === opener) return statements.column(row.line)
    }
    return this.opener(pos)! + deeper * this.unit
  }

  /** 括号里写到一半回车，foo(a,|) 这样：后面虽然是闭括号，但还要接着写 */
  private waiting(pos: number, { line, to }: Row) {
    if ((this.context.opener(this.state, pos, this.place) ?? -1) < line.from) return false
    const { code } = this.context.read(this.state, line, to, this.place), { rules } = this.place
    const inner = code.slice(Math.max(code.lastIndexOf('('), code.lastIndexOf('['), code.lastIndexOf('{')) + 1).trim()
    return !!inner && (/,$/.test(inner) || !!rules.more?.test(inner) || !!rules.opens?.test(code.trim()))
  }

  /** previous 这行下面的一行缩进多少 */
  private after(previous: Row, next: string, current: number | undefined) {
    const { statements, place: { rules, language, from } } = this, { line, to } = previous, piece = statements.piece(previous), { text } = piece
    // yaml 的 | 和 > 下面都是文字
    const scalar = language === 'yaml' ? textAt(this.state, line.from) : undefined
    if (scalar && !/["']/.test(this.state.sliceDoc(scalar.from, scalar.from + 1))) return this.statements.column(line)
    if (piece.open) return statements.block(piece) + this.unit
    if (rules.opens?.test(text)) return statements.block(piece) + this.unit
    if (rules.inner?.test(text)) return (this.opener(line.from) ?? piece.column) + this.unit
    if ((rules.jsx && jsxOpens(line.text.slice(Math.max(0, from - line.from), to - line.from)))) return piece.column + this.unit
    const head = statements.head(piece), continued = head !== piece, deeper = continued ? piece.column : piece.column + this.unit
    if (statements.continues(next, piece)) return Math.max(deeper, current ?? 0)
    if (current !== undefined && rules.starts?.test(next)) return current
    if (statements.isSingle(head)) return next.startsWith('{') ? head.column : head.column + this.unit
    if (statements.unfinished(piece)) {
      if (next.startsWith('{') && rules.semi) return head.column
      return !continued && BINARY.test(text) && statements.inList(line.from) ? piece.column : deeper
    }
    if (next.startsWith('{') && continued) return head.column
    if (rules.leaves?.test(head.text)) return Math.max(0, head.column - this.unit)
    if (language === 'yaml') return piece.column + (/^(?:-\s+)*(?=[^\s#-].*:(\s|$))/.exec(line.text.trimStart())?.[0].length ?? 0)
    if (continued && rules.semi && !head.text.startsWith('#') && !/[;,{}]$/.test(text)) return piece.column
    // 块注释结尾对齐用的空格；从哪开始还不知道时
    if (rules.block?.[1] === '*/' && /^\s+\*\/$/.test(line.text.slice(0, to - line.from)) && piece.line.from === line.from) return piece.column - (piece.column % this.unit)
    return statements.finished(head)
  }

  /** 退回外面最近一个配得上的行，比如 else 对 if。没有就不动 */
  private peer(previous: Row, after: string, current: number | undefined) {
    const { peers, single } = this.place.rules, isCase = /^case\b/.test(after)
    let least = Infinity
    for (let row: Row | undefined = previous, n = 0; row && n < 2000; row = this.statements.previous(row.line.from), n++) {
      const column = this.statements.column(row.line)
      if (column >= least) continue
      least = column
      const text = this.context.read(this.state, row.line, row.to, this.place).code.trim()
      if (isCase && /^match\b.*:$/.test(text)) return column + this.unit
      if (isCase ? /^case\b/.test(text) : peers!.test(text) && !/^case\b/.test(text)) return Math.min(column, current ?? Infinity)
      if (!column) break
    }
    return current ?? (single ? this.after(previous, after, current) : null)
  }

  private markup(previous: Row, after: string, current: number | undefined) {
    const { language } = this.place, line = (p: Row) => tagLine(p.line.text.slice(0, p.to - p.line.from), language)
    const info = line(previous)
    let base = this.statements.column(previous.line), open = info.opens || info.half
    if (info.ends || /^\/?>/.test(after)) {
      const start = this.climb(previous, (p) => line(p).half)
      if (start) base = this.statements.column(start.line)
      if (!info.ends) return base
      open ||= info.ends.body && (!start || line(start).hasBody)
    }
    if (!/^<\//.test(after)) return open ? base + this.unit : base
    return Math.max(0, Math.min(open ? base : base - this.unit, current ?? Infinity))
  }

  private climb(from: Row, found: (p: Row) => boolean) {
    for (let p: Row | undefined = from, n = 0; p && n < FAR; p = this.statements.previous(p.line.from), n++) if (found(p)) return p
    return undefined
  }
}

/** 夹在括号或标签中间时回车：中间空出一行，后半截对齐这一句的开头。光标不全是这样就给 false，走普通的回车 */
const split = (context: Context): StateCommand => ({ state, dispatch }) => {
  if (state.readOnly || !state.selection.ranges.every((r) => r.empty && between(context, state, r.head))) return false
  dispatch(state.update(state.changeByRange(({ head }) => {
    const line = state.doc.lineAt(head), own = countColumn(/^\s*/.exec(line.text)![0], state.tabSize)
    const inner = getIndentation(new IndentContext(state, { simulateBreak: head, simulateDoubleBreak: true }), head) ?? own
    // Vue 的 <script> 里顶格写，后半截就也在这一列
    const outer = inner === own && state.sliceDoc(head - 1, head) === '>' ? own : Math.max(0, inner - getIndentUnit(state)), first = `\n${indentString(state, inner)}`
    return { changes: { from: head, insert: `${first}\n${indentString(state, outer)}` }, range: EditorSelection.cursor(head + first.length) }
  }), { scrollIntoView: true, userEvent: 'input' }))
  return true
}

function between(context: Context, state: EditorState, pos: number) {
  if (/^(?:\(\)|\[\]|\{\})$/.test(state.sliceDoc(pos - 1, pos + 1))) return true
  const { rules } = context.at(state, Math.max(0, pos - 1)), line = state.doc.lineAt(pos)
  return !!(rules.markup || rules.jsx) && betweenTags(line.text.slice(0, pos - line.from), state.sliceDoc(pos, pos + 2))
}

const service = (context: Context) => indentService.of((cx: IndentContext, pos: number) => {
  const { state } = cx, breaking = cx.simulatedBreak === pos, line = state.doc.lineAt(pos)
  const current = breaking ? undefined : countColumn(/^\s*/.exec(line.text)![0], state.tabSize)
  return new Indenter(context, state, pos).at(pos, cx.textAfterPos(pos).trimStart(), current)
})

export const indentation = (context: Context) => [service(context), keymap.of([{ key: 'Enter', run: split(context) }])]
