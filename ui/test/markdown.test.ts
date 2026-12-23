import assert from 'node:assert/strict'
import { readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { outline } from '../src/markdown/outline.ts'
import { renderAll, renderPart } from '../src/markdown/render.ts'

/** 拆开的列表、表格、引用、代码块接回去，才好和整份排的比 */
function parts(text: string, limits?: Parameters<typeof outline>[1]) {
  const { parts, references, anchors } = outline(text, limits)
  const html = parts.map((p) => {
    const s = renderPart(text, p, references)
    if (!p.more) return s
    if (p.kind === 'table') return '<!--接-->' + s.slice(s.indexOf('<tbody>'))
    return '<!--接-->' + s.replace(/^<(?:ul|ol|blockquote)[^>]*>\n|^<pre><code>/, '')
  }).join('').replace(/(?:<\/(?:ul|ol|blockquote)>\n|<\/code><\/pre>\n|<\/tbody>\n<\/table>\n)<!--接-->(?:<tbody>\n)?/g, '')
  return { parts, anchors, html }
}
const plain = (html: string) => html.replace(/<code class="[^"]*">/g, '<code>')
function same(text: string, limits?: Parameters<typeof outline>[1], what = '') {
  const got = plain(parts(text, limits).html), want = plain(renderAll(text))
  if (got === want) return
  let i = 0
  while (got[i] === want[i]) i++
  assert.fail(`${what}\n拆开：${JSON.stringify(got.slice(Math.max(0, i - 80), i + 80))}\n整份：${JSON.stringify(want.slice(Math.max(0, i - 80), i + 80))}`)
}
const TINY = { small: 1, large: 40, huge: 1e9 }

test('拆开排版和整份排版一样：真的文档', () => {
  const docs = readdirSync('node_modules', { recursive: true, encoding: 'utf8' }).filter((f) => /\.md$/i.test(f)).slice(0, 150)
  assert.ok(docs.length > 20)
  for (const f of docs) {
    const text = readFileSync(`node_modules/${f}`, 'utf8').replace(/\r\n?/g, '\n')
    same(text, undefined, f)
    same(text, TINY, f)
  }
})

test('拆开排版和整份排版一样：随便拼的', () => {
  const lines = ['# 标题 [x]', '标题\n---', '文字 **粗**', '', '', '', '- 一', '- 二', '  - 小', '  接着', '    深', '+ 三', '1. 甲', '2. 乙', '7) 丙', '   内', '> 引', '> - 引里', '>', '```', '~~~js', '\t缩进',
    '| a | b |\n| - | - |\n| 1 | 2 |', '| 3 | 4 |', '---', '***', '[x]: /y', '[x]', '<div>', '</div>', '<!-- 注 -->', '- [ ] 事', '\\', '  ']
  let seed = 7
  const pick = () => lines[(seed = (seed * 1103515245 + 12345) % 2147483648) % 8191 % lines.length]!
  for (let i = 0; i < 20000; i++) {
    const text = Array.from({ length: 2 + (i % 14) }, pick).join('\n') + '\n'
    same(text, i % 2 ? TINY : undefined, JSON.stringify(text))
  }
})

test('标题的锚点：重名的加编号，链接只算显示的字', () => {
  const { anchors } = outline('# 用法\n\n文字\n\n> ## 用法\n\n## 见 [这里][x] 和 `a b`!\n\n[x]: /y\n')
  assert.deepEqual(anchors.map((a) => a.id), ['用法', '用法-1', '见-这里-和-a-b'])
})

test('标题算在它所在的那段里', () => {
  const text = Array.from({ length: 300 }, (_, i) => `## 第 ${i} 节\n\n${'说明'.repeat(30)}\n\n- 一\n\n  ### 小 ${i}\n`).join('\n')
  const { parts, anchors } = outline(text)
  assert.ok(parts.length > 5)
  assert.equal(anchors.length, 600)
  for (const { part, id } of anchors) {
    const { from, to } = parts[part]!
    assert.ok(text.slice(from, to).includes(id.replace(/^第-(\d+)-节$/, '第 $1 节').replace('-', ' ')), id)
  }
})

test('大的列表、表格、代码块、引用、长段落都拆得开', () => {
  const big = {
    列表: '- 一项\n'.repeat(20000), 编号: '1. 一项\n'.repeat(20000), 表格: '| a | b |\n| - | - |\n' + '| 1 | 2 |\n'.repeat(20000),
    代码: '```\n' + 'const a = 1\n'.repeat(20000) + '```\n', 缩进: '    code\n'.repeat(20000), 引用: '> 话\n>\n'.repeat(20000), 段落: '一行字\n'.repeat(40000), 一行: '😀'.repeat(90000),
  }
  for (const [name, text] of Object.entries(big)) {
    const { parts, references } = outline(text)
    assert.ok(parts.length > 10, name)
    for (const p of parts) assert.ok(p.to - p.from <= 8000, name)
    if (name === '编号') assert.match(renderPart(text, parts[1]!, references), new RegExp(`^<ol start="${parts[0]!.lines + 1}">`))
    if (name === '表格') assert.match(renderPart(text, parts[1]!, references), /<th>a<\/th>/)
    if (parts[0]!.kind === 'plain') assert.equal(parts.map((p) => text.slice(p.from, p.to)).join(''), text)
  }
})
