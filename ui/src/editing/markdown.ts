// Markdown：回车接着写列表和引用，退格去掉记号，选中字再粘贴网址变成链接
import { EditorSelection, Prec, type EditorState, type Line, type StateCommand } from '@codemirror/state'
import { EditorView, keymap } from '@codemirror/view'

const ITEM = /^((?:\s*>\s?)*)(\s*)([-+*]|(\d{1,9})([.)]))( {1,4}\[[ xX]\])?( +|$)/
const QUOTE = /^(?:\s*>\s?)+/

/** 在不在 ``` 围起来的代码里 */
function inFence(state: EditorState, line: Line) {
  let fence = ''
  for (const text of state.doc.iterLines(1, line.number)) {
    const mark = /^\s*(?:>\s?)*(`{3,}|~{3,})/.exec(text)?.[1]
    if (mark && (!fence || (mark[0] === fence[0] && mark.length >= fence.length))) fence = fence ? '' : mark
  }
  return !!fence
}

const one = (state: EditorState) => {
  const { main, ranges } = state.selection
  if (state.readOnly || ranges.length > 1 || !main.empty) return undefined
  const line = state.doc.lineAt(main.head)
  return inFence(state, line) ? undefined : { line, column: main.head - line.from }
}

const enter: StateCommand = ({ state, dispatch }) => {
  const at = one(state)
  if (!at) return false
  const { line, column } = at, pos = line.from + column, item = ITEM.exec(line.text), quote = QUOTE.exec(line.text)?.[0] ?? ''
  const marker = item?.[0] ?? quote
  if (!marker || column < marker.trimEnd().length) return false
  const send = (from: number, insert: string, more: { from: number; to: number; insert: string }[] = []) => {
    dispatch(state.update({ changes: [{ from, to: pos, insert }, ...more], selection: EditorSelection.cursor(from + insert.length), scrollIntoView: true, userEvent: 'input' }))
    return true
  }
  // 什么都没写就回车：不要这个记号了
  if (!/\S/.test(line.text.slice(marker.length))) {
    if (item) return send(line.from + item[1]!.length, outerMarker(state, line, item[1]!, item[2]!))
    return line.number > 1 && QUOTE.exec(state.doc.line(line.number - 1).text)?.[0].trim() === state.doc.line(line.number - 1).text.trim() ? send(line.from, '') : send(pos, `\n${quote}`)
  }
  const end = line.from + line.text.slice(0, column).trimEnd().length
  if (!item) return send(end, `\n${quote}`)
  const [, outer, space, bullet, number, dot, task, after] = item
  // 项目之间空着行的，接着空
  const gap = line.number > 2 && !state.doc.line(line.number - 1).text.trim() && /^\s*([-+*]|\d+[.)]|\s)\s/.test(state.doc.line(line.number - 2).text) ? '\n' : ''
  return send(end, `${gap}\n${outer}${space}${number ? Number(number) + 1 + dot! : bullet}${task ? task.replace(/[xX]/, ' ') : ''}${after || ' '}`, number ? renumber(state, line, outer! + space!, Number(number)) : [])
}

/** 里层的空项回车，变成外面那层的下一项 */
function outerMarker(state: EditorState, line: Line, quote: string, space: string) {
  for (let n = line.number - 1; space && n > 0; n--) {
    const m = ITEM.exec(state.doc.line(n).text)
    if (!m) { if (state.doc.line(n).text.trim()) continue; else return '' }
    if (m[1] === quote && m[2]!.length < space.length) return `${m[2]}${m[4] ? Number(m[4]) + 1 + m[5]! : m[3]}${m[7] || ' '}`
  }
  return ''
}

/** 后面接着的编号都加一 */
function renumber(state: EditorState, line: Line, indent: string, last: number) {
  const changes = []
  for (let n = line.number + 1; n <= state.doc.lines; n++) {
    const next = state.doc.line(n), m = /^((?:\s*>\s?)*\s*)(\d+)[.)]\s/.exec(next.text)
    if (m?.[1] === indent) {
      if (Number(m[2]) !== ++last) break
      changes.push({ from: next.from + indent.length, to: next.from + indent.length + m[2]!.length, insert: String(last + 1) })
    } else if (!next.text.startsWith(`${indent} `) && next.text.trim()) break // 不是这一项里面的内容
  }
  return changes
}

/** 光标正好在记号后面：列表的先换成空格，再按一次才删掉 */
const backspace: StateCommand = ({ state, dispatch }) => {
  const at = one(state)
  if (!at) return false
  const { line, column } = at, item = ITEM.exec(line.text), marker = item?.[0] ?? QUOTE.exec(line.text)?.[0] ?? ''
  if (!marker || column !== marker.length) return false
  const from = line.from + (item ? item[1]!.length + item[2]!.length : line.text.slice(0, marker.length).lastIndexOf('>'))
  const nested = !!item && line.number > 1 && ITEM.test(state.doc.line(line.number - 1).text)
  const insert = nested ? ' '.repeat(line.from + column - from) : ''
  dispatch(state.update({ changes: { from, to: line.from + column, insert }, selection: EditorSelection.cursor(from + insert.length), scrollIntoView: true, userEvent: 'delete' }))
  return true
}

const paste = EditorView.domEventHandlers({
  paste(event, view) {
    const { state } = view, { main } = state.selection, url = event.clipboardData?.getData('text/plain') ?? ''
    if (main.empty || state.readOnly || !/^(https?:\/\/|mailto:|xmpp:|www\.)\S+$/.test(url) || /[[\]\n`]|https?:/.test(state.sliceDoc(main.from, main.to)) || inFence(state, state.doc.lineAt(main.from))) return false
    view.dispatch({
      changes: [{ from: main.from, insert: '[' }, { from: main.to, insert: `](${url.startsWith('www.') ? 'https://' : ''}${url})` }], userEvent: 'input.paste', scrollIntoView: true,
    })
    return true
  },
})

export const markdown = [Prec.high(keymap.of([{ key: 'Enter', run: enter }, { key: 'Backspace', run: backspace }])), paste]
