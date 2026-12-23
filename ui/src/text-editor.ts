// 代码编辑框：CodeMirror 加 VS Code 的键位。只管显示和打字，不认识文件，只拿文件名认语言
import { closeBracketsKeymap } from '@codemirror/autocomplete'
import { history, indentMore } from '@codemirror/commands'
import { bracketMatching, indentUnit } from '@codemirror/language'
import { diff } from '@codemirror/merge'
import { highlightSelectionMatches, search } from '@codemirror/search'
import { Annotation, EditorState } from '@codemirror/state'
import {
  drawSelection, dropCursor, EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers, rectangularSelection,
} from '@codemirror/view'
import { vscodeKeymap } from '@replit/codemirror-vscode-keymap'
import { editing } from './editing'
import { toMatching } from './highlight/brackets'
import { highlight } from './highlight/extension'
import { indentOf } from './indent'
import { languageOf } from './syntax'

/** 外层换的内容，不算用户打的字 */
const outside = Annotation.define<boolean>()

const PHRASES = {
  Find: '查找', Replace: '替换为', next: '下一个', previous: '上一个', all: '全选', 'match case': '区分大小写', regexp: '正则', 'by word': '整词',
  replace: '替换', 'replace all': '全部替换', close: '关闭', 'Go to line': '跳到第几行', go: '跳转',
  'current match': '当前匹配', 'on line': '在第几行', 'replaced match on line $': '替换了第 $ 行', 'replaced $ matches': '替换了 $ 处',
}

/** 选了东西就整体缩进，没选就在光标处补到下一格 */
function tab(view: EditorView) {
  const { state } = view
  if (state.readOnly) return false
  if (state.selection.ranges.some((r) => !r.empty)) return indentMore(view)
  const unit = state.facet(indentUnit)
  view.dispatch(state.changeByRange((r) => {
    const column = r.from - state.doc.lineAt(r.from).from
    const insert = unit === '\t' ? unit : ' '.repeat(unit.length - (column % unit.length))
    return { changes: { from: r.from, insert }, range: r.map(state.changes({ from: r.from, insert }), 1) }
  }), { scrollIntoView: true, userEvent: 'input' })
  return true
}

export class TextEditor {
  readonly el: HTMLElement
  onInput = (_text: string) => {}
  private view: EditorView

  constructor(path: string, text: string, readOnly: boolean) {
    const language = languageOf(path), colors = highlight(language)
    this.view = new EditorView({
      state: EditorState.create({
        doc: text,
        extensions: [
          // 排在前面的先处理
          keymap.of([{ key: 'Tab', run: tab }, ...(colors ? [{ key: 'Shift-Mod-\\', run: toMatching }] : []), ...closeBracketsKeymap, ...vscodeKeymap]),
          EditorState.readOnly.of(readOnly),
          EditorState.allowMultipleSelections.of(true),
          EditorState.tabSize.of(4),
          EditorState.phrases.of(PHRASES),
          indentUnit.of(indentOf(text)),
          lineNumbers(), highlightActiveLineGutter(), highlightActiveLine(), drawSelection(), dropCursor(),
          history(), highlightSelectionMatches(), search({ top: true }),
          EditorView.clickAddsSelectionRange.of((e) => e.altKey), // 和 VS Code 一样，Alt+点击加光标，Shift+Alt+拖动选一块
          rectangularSelection({ eventFilter: (e) => e.altKey && e.shiftKey }),
          EditorView.theme({}, { dark: true }),
          EditorView.updateListener.of((u) => {
            if (u.docChanged && !u.transactions.some((t) => t.annotation(outside))) this.onInput(u.state.doc.toString())
          }),
          editing(language, path),
          colors ?? bracketMatching(), // 没有语言包的只能数字符
        ],
      }),
    })
    this.el = this.view.dom
  }

  /** 换成外层给的内容，光标和滚动位置尽量不动 */
  set(text: string) { this.change(text, true) }

  /** 替用户改，算一次修改，能撤销 */
  replace(text: string) { this.change(text, false) }

  focus() { this.view.focus() }
  get scroll() { return this.view.scrollDOM.scrollTop }
  set scroll(y: number) {
    // 刚建好时还没量过高度，下一帧才滚得到
    this.view.scrollDOM.scrollTop = y
    requestAnimationFrame(() => { this.view.scrollDOM.scrollTop = y })
  }

  /** 不在页面上了，停掉后台的事 */
  destroy() { this.view.destroy() }

  /** 只改不一样的地方，光标才留得住 */
  private change(text: string, fromOutside: boolean) {
    const changes = diff(this.view.state.doc.toString(), text, { scanLimit: 500, timeout: 200 })
      .map((c) => ({ from: c.fromA, to: c.toA, insert: text.slice(c.fromB, c.toB) }))
    if (changes.length) this.view.dispatch({ changes, annotations: fromOutside ? outside.of(true) : [] })
  }
}
