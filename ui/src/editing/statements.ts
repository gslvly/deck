// 一句代码写在好几行上时，找它从哪行开始、写完没有。都是当场看文字
import { countColumn, type EditorState, type Line } from '@codemirror/state'
import { textAt, type Context, type Place } from './context.ts'

const FAR = 200 // 一句最多往上找多少行
/** 不带大括号的 if、for */
const SINGLE = /^(?:.*\belse\s+)?(?:if|for|foreach|while)\b[^(]*\(/
/** 后面跟大括号的，里面的缩进看这一句的开头 */
const HEADER = /^[^=(]*\b(?:if|for|while|switch|guard|match|when|func|fun|fn|class|interface|struct|enum|trait|impl|record|object|protocol|extension)\b/

export interface Row { line: Line; to: number }

/** 一行，里面多出来的闭括号已经接回开它的那行：line 是那一行，text 是整个接好的 */
export interface Piece { line: Line; column: number; text: string; /** 还有括号开着 */ open: boolean }

/** 没配上的括号：最后一个多出来的闭括号、一共多出来几个，和有没有开着的 */
function unmatched(code: string) {
  let open = 0, close = -1, closed = 0
  for (let i = 0; i < code.length; i++) {
    if ('([{'.includes(code[i]!)) open++
    else if (')]}'.includes(code[i]!)) { if (open) open--; else { close = i; closed++ } }
  }
  return { open: open > 0, close, closed }
}

export class Statements {
  private context: Context
  private state: EditorState
  private place: Place

  constructor(context: Context, state: EditorState, place: Place) {
    this.context = context
    this.state = state
    this.place = place
  }

  /** pos 前面最近一行有字的；pos 在行中间就是这一行的前半截 */
  previous(pos: number): Row | undefined {
    for (let line = this.state.doc.lineAt(pos), to = pos; ; line = this.state.doc.lineAt(line.from - 1), to = line.to) {
      const text = line.text.slice(0, to - line.from)
      if (/\S/.test(text) && !this.place.rules.skips?.test(text)) return { line, to }
      if (!line.from) return undefined
    }
  }

  column(line: Line) { return countColumn(/^\s*/.exec(line.text)![0], this.state.tabSize) }

  piece({ line, to }: Row): Piece {
    const { state, context, place } = this, text = textAt(state, line.from)
    let code = context.read(state, line, to, place).code
    const { open } = unmatched(code)
    for (let n = 0; n < FAR; n++) {
      const { close } = unmatched(code), opener = close < 0 ? undefined : context.opener(state, line.from + close, place)
      const pair = opener === undefined ? '' : state.sliceDoc(opener, opener + 1) + code[close]
      if (opener === undefined || !/^(?:\(\)|\[\]|\{\})$/.test(pair)) break
      line = state.doc.lineAt(opener)
      code = context.read(state, line, opener, place).code + pair + code.slice(close + 1)
    }
    // 跨行的字符串、注释在这行结束：从开始的那行算
    if (text && text.from >= place.from && text.to <= to && line.from === state.doc.lineAt(to).from) {
      const start = state.doc.lineAt(text.from), isComment = !!place.rules.block && state.sliceDoc(text.from, text.from + place.rules.block[0].length) === place.rules.block[0]
      line = start
      code = `${context.read(state, start, text.from, place).code}${isComment ? '' : '_'}${code.trim()}`
    }
    return { line, column: this.column(line), text: code.trim(), open }
  }

  /** 这一句从哪行开始 */
  head(piece: Piece): Piece {
    const { more, starts } = this.place.rules
    if (!more && !starts) return piece
    for (let n = 0; n < FAR; n++) {
      const row = piece.line.from > this.place.from ? this.previous(piece.line.from) : undefined
      if (!row || row.line.from < this.place.from) break
      const above = this.piece(row)
      if (above.open || !above.text || !(this.unfinished(above) || (starts?.test(piece.text) && !/[,;:]$/.test(above.text)))) break
      piece = above
    }
    return piece
  }

  unfinished({ line, text }: Piece) {
    const { more, comma, opens } = this.place.rules
    return !opens?.test(text) && (!!more?.test(text) || (text.endsWith(',') && !!comma?.test(text) && !this.inList(line.from)))
  }

  /** 接着上面写的一句 */
  continues(next: string, above: Piece) { return !!this.place.rules.starts?.test(next) && !!above.text && !/[,;:{}]$/.test(above.text) }

  /** 大括号里面、大括号收尾时按哪行算 */
  block(piece: Piece) {
    const head = this.head(piece)
    return head !== piece && HEADER.test(head.text) && !/^(?:extends|implements|throws|where|:)/.test(piece.text) ? head.column : piece.column
  }

  /** 只有条件，要做的事写在下一行 */
  isSingle({ text }: Piece) {
    if (!this.place.rules.single) return false
    const start = SINGLE.exec(text)?.[0].length
    if (!start) return /\belse$/.test(text)
    const { close, closed } = unmatched(text.slice(start))
    return closed === 1 && start + close === text.length - 1
  }

  /** 这一句写完了，下一句缩进多少 */
  finished(head: Piece) {
    let column = head.column
    for (let at = head, n = 0; n < FAR && this.place.rules.single && at.line.from > this.place.from; n++) {
      const row = this.previous(at.line.from)
      if (!row) break
      const above = this.piece(row), start = this.head(above)
      if (above.open || !this.isSingle(start) || start.column >= column) break
      at = start
      column = start.column
    }
    return column
  }

  /** 括号里写条件，&& 后面不再多缩：外面那个是圆括号或方括号 */
  inList(pos: number) {
    const opener = this.context.opener(this.state, pos, this.place)
    return opener !== undefined && this.state.sliceDoc(opener, opener + 1) !== '{'
  }
}
