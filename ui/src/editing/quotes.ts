// 打引号时要不要补一对。CodeMirror 的 closeBrackets 靠语法树判断在不在字符串里，这里没有树，先看一眼这一行再交给它
import { insertBracket } from '@codemirror/autocomplete'
import { CharCategory, EditorSelection, type EditorState } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { textAt, type Context } from './context.ts'
import { quoteInTag } from './tags.ts'

/** 要放在 closeBrackets 前面 */
export const quotes = (context: Context) => EditorView.inputHandler.of((view, from, to, typed, insert) => {
  const { state } = view, { main, ranges } = state.selection
  if (view.compositionStarted || state.readOnly || ranges.length > 1 || from !== to || from !== main.head || !/^['"`]$/.test(typed)) return false
  const { rules } = context.at(state, from)
  if (!rules.pairs.includes(typed) || !(rules.markup || rules.strings.includes(typed))) return false
  const pair = (text: string) => {
    // 借它的记号：接着打闭引号时它会跳过去，不会多一个
    const spaced = state.update({ changes: { from, insert: ' ' }, selection: { anchor: from } }).state, effects = insertBracket(spaced, typed)?.effects ?? []
    view.dispatch({ changes: { from, insert: text }, selection: EditorSelection.cursor(from + 1), effects, scrollIntoView: true, userEvent: 'input.type' })
    return true
  }
  const before = look(context, state, from, typed)
  if (state.sliceDoc(from, from + 1) === typed) return before === 'free' ? pair(typed + typed) : false
  if (rules.triple.includes(typed) && state.sliceDoc(from - 2, from) === typed + typed && look(context, state, from - 2, typed) === 'free' && starts(state, from - 2, rules.prefixes)) return pair(typed.repeat(4))
  if (before === 'free' || before === 'other') return false
  view.dispatch(insert())
  return true
})

/** inside：在这种引号里，再打就是关上；ended：刚关上；other：在注释或别的引号里 */
function look(context: Context, state: EditorState, pos: number, quote: string): 'inside' | 'ended' | 'other' | 'free' {
  const outer = textAt(state, pos)
  if (outer) return state.sliceDoc(outer.from, outer.from + 3).includes(quote) ? 'inside' : 'other'
  const place = context.at(state, pos)
  if (place.rules.markup) {
    const open = quoteInTag(state.sliceDoc(Math.max(place.from, pos - 2000), pos))
    return open ? (open === quote ? 'inside' : 'other') : state.sliceDoc(pos - 1, pos) === quote ? 'ended' : 'free'
  }
  const found = context.read(state, state.doc.lineAt(pos), pos, place)
  if (found.quote) return found.quote === quote ? 'inside' : 'other'
  return found.comment ? 'other' : found.ended === quote ? 'ended' : 'free'
}

/** 前面是不是能开始一个字符串：不接着字，或者接着 r、f 这样的字母 */
function starts(state: EditorState, pos: number, prefixes: string[]) {
  const word = (at: number) => at > 0 && state.charCategorizer(at)(state.sliceDoc(at - 1, at)) === CharCategory.Word
  return !word(pos) || prefixes.some((p) => state.sliceDoc(pos - p.length, pos) === p && !word(pos - p.length))
}
