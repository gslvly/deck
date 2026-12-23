// 把一段 Markdown 写成 HTML。文件可能是别人写的，里面的 HTML 一律当文字显示，不能让它在这个页面里执行
import MarkdownIt, { type Token } from 'markdown-it'
import type { Outline, Part } from './outline.ts'

export function parser() {
  const md = new MarkdownIt({ html: true, linkify: true })
  md.linkify.set({ fuzzyLink: false }) // 不然 README.md 会被当成网址
  return md
}

const md = parser()
const { escapeHtml } = md.utils
const html = (s: string) => (/^\s*<!--[\s\S]*-->\s*$/.test(s) ? '' : /^<br\s*\/?>$/i.test(s) ? '<br>' : escapeHtml(s))
md.renderer.rules.html_inline = (tokens, i) => html(tokens[i]!.content)
md.renderer.rules.html_block = (tokens, i) => { const s = html(tokens[i]!.content); return s && `<p>${s}</p>` }
// 先不给 src，免得浏览器自己去找
md.renderer.rules.image = (tokens, i) => {
  const t = tokens[i]!
  return `<img data-src="${escapeHtml(String(t.attrGet('src') ?? ''))}" alt="${escapeHtml(t.content)}" title="${escapeHtml(String(t.attrGet('title') ?? ''))}">`
}

/** 一整份直接写，测试拿它对照 */
export const renderAll = (text: string) => md.render(text)

export function renderPart(text: string, part: Part, references: Outline['references']) {
  const source = text.slice(part.from, part.to)
  if (part.kind === 'code') return `<pre><code>${escapeHtml(part.indent ? dedent(source, part.indent, text[part.from - 1] !== '\n') : source)}</code></pre>\n`
  if (part.kind === 'plain') return `<pre class="plain">${escapeHtml(source)}</pre>\n`
  const env = { references }
  // 表格拆开后每段都带上表头，列宽各段自己定，往下看时也知道哪列是什么
  const tokens = md.parse(part.head ? text.slice(...part.head) + source : source, env)
  if (part.kind === 'list') asWhole(tokens, part)
  return md.renderer.render(tokens, md.options, env)
}

/** 单看这几项，会猜错整个列表紧不紧凑、从几开始数 */
function asWhole(tokens: Token[], { loose, start }: Part) {
  for (const t of tokens) if (t.level === 2 && t.type.startsWith('paragraph_')) t.hidden = !loose
  if (start !== undefined) tokens[0]!.attrs = start === 1 ? null : [['start', String(start)]]
}

/** 去掉代码块每行开头的缩进，制表符算到下一个 4 的倍数。halfway：从一行的中间开始，这半行不动 */
function dedent(text: string, indent: number, halfway: boolean) {
  const first = halfway ? (text.indexOf('\n') + 1 || text.length) : 0
  return text.slice(0, first) + text.slice(first).replace(indent === 4 ? /^(?: {0,3}\t| {1,4})/gm : new RegExp(`^ {1,${indent}}`, 'gm'), '')
}
