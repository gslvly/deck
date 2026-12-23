// Ctrl+Shift+[ 能收起哪些行：下面缩进更深的，Markdown 是标题下面的
import { foldService } from '@codemirror/language'
import { countColumn, type EditorState, type Line } from '@codemirror/state'

export const folding = (language: string) => foldService.of((state, start, end) => {
  const line = state.doc.lineAt(start)
  const last = language === 'markdown' ? section(state, line) : deeper(state, line)
  if (!last || last.to <= end) return null
  // 下一行是闭括号就连着收，看起来是 { … }
  const next = last.number < state.doc.lines ? state.doc.line(last.number + 1).text : '', space = /^\s*/.exec(next)![0].length
  return { from: end, to: /[([{]\s*$/.test(line.text) && /^\s*[)\]}]/.test(next) ? last.to + 1 + space : last.to }
})

function deeper(state: EditorState, first: Line) {
  const column = (line: Line) => (line.text.trim() ? countColumn(/^\s*/.exec(line.text)![0], state.tabSize) : Infinity)
  const own = column(first)
  let last: Line | undefined
  for (let n = first.number + 1; n <= state.doc.lines; n++) {
    const line = state.doc.line(n), at = column(line)
    if (at <= own) break
    if (at < Infinity) last = line
  }
  return last
}

function section(state: EditorState, first: Line) {
  const level = (text: string) => /^#{1,6}(?=\s)/.exec(text)?.[0].length ?? 7, own = level(first.text)
  if (own === 7) return undefined
  let last: Line | undefined
  for (let n = first.number + 1; n <= state.doc.lines; n++) {
    const line = state.doc.line(n)
    if (level(line.text) <= own) break
    if (line.text.trim()) last = line
  }
  return last
}
