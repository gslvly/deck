// HTML、XML、Vue、JSX 的标签：补结束标签，算这一行开了几层
import { EditorSelection, type EditorState } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import type { Context } from './context.ts'

const VOID = /^(area|base|br|col|command|embed|frame|hr|img|input|keygen|link|meta|param|source|track|wbr|menuitem)$/i
const NAME = '[A-Za-z_][\\w.:-]*'
const BRACES = '\\{(?:[^{}]|\\{(?:[^{}]|\\{[^{}]*\\})*\\})*\\}'
const ATTRIBUTE = `(?:\\s*${BRACES}|\\s+[^\\s"'<>/={}]+(?:\\s*=\\s*(?:"[^"]*"|'[^']*'|${BRACES}|[^\\s"'<>={}\`]+))?)`
/** 一个标签，或者 <>、</>，或者注释 */
const TAGS = new RegExp(`<!--[^]*?(?:-->|$)|<(/?)(${NAME})?((?:${ATTRIBUTE})*)\\s*(/?)>`, 'g')
const OPEN_END = new RegExp(`^<(${NAME})(?:${ATTRIBUTE})*\\s*$`)
const NEAR = 4000 // 一个标签最多往前看多远
const FAR = 200_000

/** 光标前正好是一个没写 > 的开始标签，给出名字；<> 给空的。inCode 是在代码里，要和比大小、泛型分清 */
function tagBefore(text: string, jsx: boolean, inCode: boolean) {
  for (let i = text.lastIndexOf('<'); i >= 0; i = i ? text.lastIndexOf('<', i - 1) : -1) {
    if (inCode && /[\w)\]]\s*$/.test(text.slice(Math.max(0, i - 40), i).replace(/\b(return|default|yield|await)\s*$/, ''))) continue
    const rest = text.slice(i)
    if (jsx && rest === '<') return ''
    const name = OPEN_END.exec(rest)?.[1]
    if (name && !rest.trimEnd().endsWith('/')) return name
  }
  return undefined
}

/** 还没关上的标签，外面的在前 */
function unclosed(text: string, html: boolean, jsx = false) {
  const open: string[] = []
  for (const m of text.matchAll(TAGS)) {
    const [whole, close, name = '', , self] = m
    if (whole.startsWith('<!--') || self || (html && VOID.test(name)) || (!jsx && !name)) continue
    if (jsx && !close && /[\w)\]]/.test(text[m.index - 1] ?? '')) continue
    if (!close) open.push(name)
    else if (open.includes(name)) open.length = open.lastIndexOf(name)
  }
  return open
}

/** 后面有没有多出来的结束标签正好配这个名字 */
function closedAfter(text: string, before: string[], name: string, html: boolean, jsx: boolean) {
  // 新开的这个会占掉第一个多出来的，外面还有几个同名的就还要几个
  let need = 1 + before.filter((n) => n === name).length, depth = 0
  for (const m of text.matchAll(TAGS)) {
    const [, close, tag = '', , self] = m
    if (tag !== name || self || (html && VOID.test(tag)) || (jsx && !close && /[\w)\]]/.test(text[m.index - 1] ?? ''))) continue
    if (!close) depth++
    else if (depth) depth--
    else if (!--need) return true
  }
  return false
}

/** 打 > 补 </名字>，打 </ 补上最里面还没关的名字 */
export const closeTags = (context: Context) => EditorView.inputHandler.of((view, from, to, text, insert) => {
  if (view.composing || view.state.readOnly || from !== to || (text !== '>' && text !== '/')) return false
  const base = insert(), { state } = base
  const found = state.changeByRange((range) => ({ range, ...completion(context, state, range.head, text) }))
  if (found.changes.empty) return false
  view.dispatch([base, state.update(found, { userEvent: 'input.complete', scrollIntoView: true })])
  return true
})

function completion(context: Context, state: EditorState, head: number, typed: string) {
  const place = context.at(state, head - 1), { rules, language } = place
  if ((!rules.markup && !rules.jsx) || state.sliceDoc(head - 1, head) !== typed) return {}
  const jsx = !!rules.jsx, html = !jsx && language !== 'xml'
  // 夹在别的语言里的一小段（JSX 里的大括号），标签可能从外面开始
  const start = jsx ? 0 : place.from, before = (length: number) => state.sliceDoc(Math.max(start, head - 1 - length), head - 1)
  const next = state.sliceDoc(head, head + 1) === '>' ? 1 : 0
  if (typed === '>') {
    const name = tagBefore(before(NEAR), jsx, jsx && language !== 'jsx-text')
    if (name === undefined || (html && VOID.test(name))) return {}
    if (closedAfter(state.sliceDoc(head + next, head + FAR), unclosed(before(FAR), html, jsx), name, html, jsx)) return {}
    return { changes: { from: head, to: head + next, insert: `</${name}>` } }
  }
  if (state.sliceDoc(head - 2, head) !== '</') return {}
  const name = unclosed(before(FAR).slice(0, -1), html, jsx).at(-1)
  if (name === undefined) return {}
  return { changes: { from: head, to: head + next, insert: `${name}>` }, range: EditorSelection.cursor(head + name.length + 1, -1) }
}

/** 光标是不是正好夹在 <a> 和 </a> 中间；line 是光标前的半行 */
export const betweenTags = (line: string, after: string) => after.startsWith('</') && line.endsWith('>') && !/(?:\/|--|=|<\/[^<]*)>$/.test(line)

/** 标签写到一半，停在它的哪种引号里 */
export function quoteInTag(text: string) {
  let quote = ''
  for (const ch of text.slice(Math.max(0, text.lastIndexOf('<')))) if (/["']/.test(ch) && (!quote || quote === ch)) quote = quote ? '' : ch
  return quote
}

/** 一行里标签的样子。属性的值先去掉，里面的 > 不算 */
export function tagLine(text: string, language: string) {
  const clean = text.replace(/<!--.*?-->/g, '').replace(/=\s*(?:"[^"]*"|'[^']*')/g, ''), html = language !== 'xml'
  const end = /^[^<>]*?(\/?)>/.exec(clean), rest = end ? clean.slice(end[0].length) : clean
  const flat = (name: string) => language === 'vue' && /^(script|style)$/.test(name) // Vue 里这两段习惯顶格写
  const started = new RegExp(`<(${NAME})(?:\\s[^<>]*)?$`).exec(clean)?.[1]
  return {
    /** 有个标签写到行尾还没写完 */
    half: !!started,
    /** 有没关上的标签 */
    opens: unclosed(rest, html).some((name) => !flat(name)),
    /** 上面没写完的标签在这行写完了；body 说它后面有内容 */
    ends: end ? { body: !end[1] && !/<\//.test(rest) } : undefined,
    /** 没写完的那个标签有没有内容 */
    hasBody: !!started && !flat(started) && !(html && VOID.test(started)),
  }
}

/** JSX 的这一行下面要不要多一层：标签没关，或者写到一半 */
export const jsxOpens = (text: string) =>
  /^\s*>\s*$/.test(text) || unclosed(text, false, true).length > 0 || new RegExp(`(?:^|[^\\w)\\]\\s])\\s*<${NAME}(?:${ATTRIBUTE})*\\s*$`).test(text)
