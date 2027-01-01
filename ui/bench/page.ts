// 染色测量用的页面：编辑框的配置和正式的差不多，颜色换成 tree-sitter 的。由 tools/bench.mts 遥控
import { history } from '@codemirror/commands'
import { highlightSelectionMatches, openSearchPanel, search, SearchQuery, setSearchQuery } from '@codemirror/search'
import { EditorState } from '@codemirror/state'
import { drawSelection, dropCursor, EditorView, highlightActiveLine, highlightActiveLineGutter, keymap, lineNumbers } from '@codemirror/view'
import { vscodeKeymap } from '@replit/codemirror-vscode-keymap'
import go from '../../shell/transfer.go?raw'
import ts from '../src/tree.ts?raw'
import { editing } from '../src/editing/index.ts'
import { highlight } from '../src/highlight/extension.ts'
import '../src/base.css'
import '../src/preview.css'
import { languageOf } from '../src/syntax.ts'
import vue from '../test/samples/member-list.vue?raw'

const LINES = 30_000
const times = (text: string, lines: number) => Array(Math.ceil(lines / text.split('\n').length)).fill(text).join('\n')
/** 三段都很长的 Vue */
function longVue() {
  const [, script, template, style] = /<script[^>]*>\n([^]*)<\/script>[^]*?<template>\n([^]*)<\/template>\n\n<style[^>]*>\n([^]*)<\/style>/.exec(vue)!
  const third = LINES / 3
  return `<script setup lang="ts">\n${times(script!, third)}</script>\n\n<template>\n${times(template!, third)}</template>\n\n<style lang="scss">\n${times(style!, third)}</style>\n`
}
const SAMPLES = Object.entries(import.meta.glob<string>('../test/samples/*', { exhaustive: true, query: '?raw', import: 'default', eager: true })).map(([path, text]) => [path.slice(path.lastIndexOf('/') + 1), () => text])
const TEXTS: Record<string, () => string> = { ...Object.fromEntries(SAMPLES), go: () => times(go, LINES), typescript: () => times(ts, LINES), vue: longVue, 'vue-short': () => vue }

const longTasks: number[] = []
new PerformanceObserver((list) => { for (const e of list.getEntries()) longTasks.push(Math.round(e.duration)) }).observe({ type: 'longtask', buffered: true })

let view: EditorView | undefined
/** 没改字的更新，也就是颜色到了 */
let repaints = 0
const ime = { start: 0, end: 0 }

/** 看得见的行里有没有染了色的字 */
function colored() {
  const box = view!.scrollDOM.getBoundingClientRect()
  for (const span of view!.contentDOM.querySelectorAll('.cm-line span[style]')) {
    const { top, bottom } = span.getBoundingClientRect()
    if (bottom > box.top && top < box.bottom) return true
  }
  return false
}
/** 从 start 到看得见颜色过了多久；到画出来还要下一帧 */
function untilColored(start: number) {
  return new Promise<{ inPage: number; painted: number }>((done) => {
    let inPage = 0
    const check = () => {
      if (inPage || !colored()) return
      inPage = performance.now() - start
      watch.disconnect()
      requestAnimationFrame(() => setTimeout(() => done({ inPage, painted: performance.now() - start })))
    }
    // 颜色可能先到、滚动后到，所以每一帧也看一眼
    const each = () => { check(); if (!inPage) requestAnimationFrame(each) }
    const watch = new MutationObserver(check)
    watch.observe(document.body, { subtree: true, childList: true, attributes: true })
    each()
  })
}

const bench = {
  longTasks, ime,
  get repaints() { return repaints },
  text: () => view!.state.doc.toString(),
  composing: () => view!.composing,
  close() { view?.destroy(); view = undefined },
  async open(name: string) {
    const doc = TEXTS[name]!(), language = languageOf(name) || name.split('-')[0]!, start = performance.now()
    view = new EditorView({
      parent: document.querySelector('.content')!,
      state: EditorState.create({
        doc,
        extensions: [
          keymap.of(vscodeKeymap), lineNumbers(), highlightActiveLineGutter(), highlightActiveLine(), drawSelection(), dropCursor(), history(),
          highlightSelectionMatches(), search({ top: true }), EditorView.theme({}, { dark: true }),
          editing(language), highlight(language)!,
          EditorView.updateListener.of((u) => { if (!u.docChanged && !u.viewportChanged && !u.selectionSet && !u.focusChanged) repaints++ }),
          EditorView.domEventHandlers({ compositionstart: () => { ime.start++ }, compositionend: () => { ime.end++ } }),
        ],
      }),
    })
    const created = performance.now() - start
    return { lines: view.state.doc.lines, created, ...await untilColored(start) }
  },
  /** 滚到第几行（0 到 1 的比例），多久有颜色 */
  jump(ratio: number) {
    const line = view!.state.doc.line(Math.max(1, Math.round(view!.state.doc.lines * ratio))), start = performance.now()
    view!.dispatch({ selection: { anchor: line.to }, effects: EditorView.scrollIntoView(line.to, { y: 'center' }) })
    view!.contentDOM.getBoundingClientRect()
    return new Promise((done) => requestAnimationFrame(() => done(untilColored(start))))
  },
  /** 光标放到 ratio 之后第一处 after 的后面 */
  put(after: string, ratio = 0) {
    const text = bench.text(), at = text.indexOf(after, Math.floor(text.length * ratio)) + after.length
    view!.dispatch({ selection: { anchor: at }, effects: EditorView.scrollIntoView(at, { y: 'center' }) })
    view!.focus()
    return at
  },
  /** 选中第一处 word */
  select(word: string) {
    const at = bench.text().indexOf(word)
    view!.dispatch({ selection: { anchor: at, head: at + word.length } })
    view!.focus()
  },
  find(word: string) {
    openSearchPanel(view!)
    view!.dispatch({ effects: setSearchQuery.of(new SearchQuery({ search: word })) })
  },
  caret: () => view!.state.selection.main.head,
  /** at 这个位置的字现在是什么颜色 */
  colorAt(at: number) {
    const { node, offset } = view!.domAtPos(at, 1)
    const element = node.nodeType === 3 ? node.parentElement! : (node.childNodes[offset] ?? node) as Element
    return getComputedStyle(element).color
  },
}
Object.assign(window, { bench })
