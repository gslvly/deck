// 单测里模拟打字：不开页面，按编辑框的顺序走输入处理和快捷键。文字里的 | 是光标，要写真的竖线就用 ¦
import { insertNewlineAndIndent } from '@codemirror/commands'
import { indentUnit } from '@codemirror/language'
import { EditorSelection, EditorState, type Extension, type StateCommand, type Transaction, type TransactionSpec } from '@codemirror/state'
import { EditorView, keymap, type KeyBinding } from '@codemirror/view'
import { editing } from '../src/editing/index.ts'
import { type Region, regions, setRegions } from '../src/highlight/regions.ts'
import { isText } from '../src/highlight/pairs.ts'
import { packName } from '../src/highlight/languages.ts'
import { colorsOf, openDocument } from '../tools/packs-node.mts'

export class Keyboard {
  state: EditorState
  private language: string

  constructor(language: string, marked: string, unit = '  ', extra: Extension = [editing(language), regions]) {
    this.language = language
    const at = marked.indexOf('|')
    this.state = EditorState.create({
      doc: marked.replace('|', '').replaceAll('¦', '|'), selection: EditorSelection.cursor(Math.max(0, at)),
      extensions: [extra, indentUnit.of(unit), EditorState.tabSize.of(4)],
    })
  }

  /** 等 Worker 那头算好嵌着的语言，和真的一样 */
  async settle() {
    if (!packName(this.language)) return this
    const text = this.state.doc.toString(), document = openDocument(packName(this.language), text), found: Region[] = [], texts: Region[] = []
    const all = [{ from: 0, to: text.length }]
    await colorsOf(document, all)
    const runs = document.colors(all, found)!
    for (let i = 0; i < runs.length; i += 3) {
      if (!isText(runs[i + 2]!)) continue
      const last = texts.at(-1)
      if (last?.to === runs[i]) last!.to = runs[i + 1]!
      else texts.push({ from: runs[i]!, to: runs[i + 1]!, language: '' })
    }
    found.push(...texts.filter((r) => text.slice(r.from, r.to).includes('\n')))
    document.destroy()
    this.dispatch({ effects: setRegions.of(found) })
    return this
  }

  type(text: string) {
    for (const ch of text) {
      if (ch === '\n') { this.key('Enter', insertNewlineAndIndent); continue }
      if (ch === '\b') { this.key('Backspace', ({ state, dispatch }) => { dispatch(state.update({ changes: { from: Math.max(0, state.selection.main.head - 1), to: state.selection.main.head }, userEvent: 'delete.backward' })); return true }); continue }
      const { from, to } = this.state.selection.main, insert = () => this.state.update(this.state.replaceSelection(ch), { userEvent: 'input.type' })
      const view = this.view
      if (!this.state.facet(EditorView.inputHandler).some((h) => h(view, from, to, ch, insert))) this.dispatch(insert())
    }
    return this
  }

  run(command: StateCommand) { command(this.view as never); return this }

  /** 光标处标上 | */
  toString() {
    const { head } = this.state.selection.main, text = this.state.doc.toString()
    return `${text.slice(0, head)}|${text.slice(head)}`
  }

  private key(key: string, fallback: StateCommand) {
    const found = this.state.facet(keymap).flat().find((b: KeyBinding) => b.key === key && b.run!(this.view))
    if (!found) fallback(this.view as never)
  }

  private dispatch = (...specs: (Transaction | TransactionSpec | readonly Transaction[])[]) => {
    for (const s of specs.flat() as (Transaction | TransactionSpec)[]) this.state = ('state' in s ? s : this.state.update(s)).state
  }

  private get view() {
    const me = this
    return { get state() { return me.state }, dispatch: this.dispatch, composing: false, compositionStarted: false } as unknown as EditorView
  }
}
