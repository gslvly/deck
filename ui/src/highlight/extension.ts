// 接到 CodeMirror 上：把改动、看得见的范围和光标告诉 Worker，算好了就换上。等的时候旧颜色跟着字走
import { type Extension, RangeSetBuilder, type StateEffect } from '@codemirror/state'
import { Decoration, ViewPlugin, type DecorationSet, type EditorView, type ViewUpdate } from '@codemirror/view'
import { brackets, setPairs } from './brackets.ts'
import { Client, type Session } from './client.ts'
import { packName } from './languages.ts'
import { isText } from './pairs.ts'
import { type Region, regions, setRegions } from './regions.ts'
import type { Colors } from './protocol.ts'
import { PALETTE, styleOf } from './theme.ts'

const client = new Client(() => new Worker(new URL('./worker.ts', import.meta.url), { type: 'module' }))

// 接着词尾打的字先跟着那个词的颜色
const MARKS = PALETTE.map((look) => Decoration.mark({ attributes: { style: styleOf(look) }, inclusiveEnd: true }))

class Highlight {
  decorations: DecorationSet = Decoration.none
  private version = 0
  private session: Session

  constructor(private view: EditorView, language: string) {
    this.session = client.open(language, view.state.doc.toString(), (colors) => this.show(colors))
    this.look()
  }

  update(u: ViewUpdate) {
    if (u.docChanged) {
      this.decorations = this.decorations.map(u.changes)
      this.session.change(++this.version, u.changes.toJSON())
    }
    if (u.docChanged || u.viewportChanged || u.selectionSet) this.look()
  }

  destroy() { this.session.close() }

  private look() {
    const { visibleRanges, state: { doc, selection } } = this.view
    this.session.view(visibleRanges.map(({ from, to }) => ({ from, to })), selection.ranges.filter((r) => r.empty).map((r) => r.head), doc.lineAt(selection.main.from).from)
  }

  private show({ version, runs, regions: languages, pairs }: Colors) {
    if (version !== this.version) return // 算的时候又改了，等下一份
    const out = new RangeSetBuilder<Decoration>()
    for (let i = 0; i < runs.length; i += 3) out.add(runs[i]!, runs[i + 1]!, MARKS[runs[i + 2]!]!)
    const next = out.finish(), { state } = this.view, effects: StateEffect<unknown>[] = []
    const now = [...languages, ...this.texts(runs)]
    if (JSON.stringify(now) !== JSON.stringify(state.field(regions))) effects.push(setRegions.of(now))
    if (String(pairs) !== String(state.field(brackets).pairs)) effects.push(setPairs.of(pairs))
    const changed = !same(this.decorations, next)
    if (changed) this.decorations = next
    if (changed || effects.length) this.view.dispatch({ effects }) // 颜色不在 effects 里，空的一笔也能让编辑框来取
  }

  /** 跨行的字符串和注释 */
  private texts(runs: Uint32Array) {
    const { doc } = this.view.state, found: Region[] = []
    for (let i = 0; i < runs.length; i += 3) {
      if (!isText(runs[i + 2]!)) continue
      const from = runs[i]!, last = found.at(-1)
      // 转义字符的颜色不同，但还在同一个字符串里
      if (last?.to === from) last.to = runs[i + 1]!
      else found.push({ from, to: runs[i + 1]!, language: '' })
    }
    return found.filter((r) => doc.lineAt(r.from).to < r.to)
  }
}

/** 颜色没变就不用再更新一遍界面。RangeSet.eq 对只有标记的集合不准（总说一样），所以自己比 */
function same(a: DecorationSet, b: DecorationSet) {
  if (a.size !== b.size) return false
  const x = a.iter(), y = b.iter()
  for (; x.value && y.value; x.next(), y.next()) if (x.from !== y.from || x.to !== y.to || x.value !== y.value) return false
  return x.value === y.value
}

/** 还没有语言包的给 undefined */
export function highlight(name: string): Extension | undefined {
  const language = packName(name)
  return language ? [regions, brackets, ViewPlugin.define((view) => new Highlight(view, language), { decorations: (h) => h.decorations })] : undefined
}
