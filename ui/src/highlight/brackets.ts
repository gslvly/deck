// 光标旁边配对的括号：画框，Ctrl+Shift+\ 跳过去。配对是 Worker 按语法树算的
import { StateEffect, StateField, type EditorState } from '@codemirror/state'
import { Decoration, EditorView, type Command } from '@codemirror/view'

/** 前一个是光标旁边的，后一个是和它配对的 */
export type Pair = readonly [number, number]
export const setPairs = StateEffect.define<readonly Pair[]>()

const MARK = Decoration.mark({ class: 'cm-matchingBracket' })

/** 光标还在旁边才留着，走开了不等 Worker 就去掉 */
const touching = (state: EditorState, pairs: readonly Pair[]) =>
  pairs.filter(([at]) => state.selection.ranges.some((r) => r.empty && (r.head === at || r.head === at + 1)))

export const brackets = StateField.define<{ pairs: readonly Pair[] }>({
  create: () => ({ pairs: [] }),
  update(value, tr) {
    let { pairs } = value
    if (tr.docChanged) pairs = pairs.filter((p) => p.every((at) => !tr.changes.touchesRange(at, at + 1) || tr.changes.mapPos(at, 1) < tr.changes.mapPos(at + 1, -1))).map(([a, b]) => [tr.changes.mapPos(a, 1), tr.changes.mapPos(b, 1)])
    for (const e of tr.effects) if (e.is(setPairs)) pairs = e.value
    if (pairs.length && (tr.docChanged || tr.selection || pairs !== value.pairs)) pairs = touching(tr.state, pairs)
    return pairs === value.pairs ? value : { pairs }
  },
  provide: (field) => EditorView.decorations.from(field, ({ pairs }) => {
    const places = new Set(pairs.flat().sort((a, b) => a - b))
    return Decoration.set([...places].map((at) => MARK.range(at, at + 1)))
  }),
})

/** 跳到配对的括号，光标停在它外面还是里面和出发时一样 */
export const toMatching: Command = (view) => {
  const { state } = view, pair = state.field(brackets, false)?.pairs.find(([at]) => touching(state, [[at, at]]).length && [at, at + 1].includes(state.selection.main.head))
  if (!pair) return true // 没有配对就不动，别让后面数字符的接手
  const [at, other] = pair
  view.dispatch({ selection: { anchor: state.selection.main.head === at ? other + 1 : other }, scrollIntoView: true, userEvent: 'select' })
  return true
}
