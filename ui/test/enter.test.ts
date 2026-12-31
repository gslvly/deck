// 回车时的缩进。和真的一样一个字一个字地打，每打一个字都等 Worker 那头算好
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { insertNewlineAndIndent } from '@codemirror/commands'
import { indentUnit } from '@codemirror/language'
import { EditorSelection, EditorState, type Transaction } from '@codemirror/state'
import { type EditorView, keymap } from '@codemirror/view'
import { editing } from '../src/editing/index.ts'
import { regions } from '../src/highlight/regions.ts'
import { LANGS } from '../src/syntax.ts'
import { BRACES } from './enter-braces.ts'
import { OTHERS } from './enter-others.ts'
import { Keyboard } from './keyboard.ts'

export type Case = [before: string, typed: string, after: string]

const unit = (language: string) => {
  if (/^(?:go|make)$/.test(language)) return '\t'
  return /^(?:python|java|csharp|rust|php|c|cpp|kotlin|swift)$/.test(language) ? '    ' : '  '
}

const CASES = { ...BRACES, ...OTHERS }
for (const [language, cases] of Object.entries(CASES)) {
  test(`${language || '认不出的语言'}：回车时的缩进`, async () => {
    for (const [before, typed, after] of cases) {
      const keyboard = new Keyboard(language, before, unit(language))
      for (const ch of typed.replaceAll('¦', '|')) (await keyboard.settle()).type(ch)
      assert.equal(String(keyboard), after.replaceAll('¦', '|'), JSON.stringify(before))
    }
  })
}

test('自己打闭括号，退回开它的那行', async () => {
  for (const language of 'c cpp csharp css dart go groovy java javascript json kotlin less nginx php powershell proto rust scss swift tsx typescript yaml'.split(' ')) {
    const u = unit(language), keyboard = await new Keyboard(language, `a {\n${u}|`, u).settle()
    assert.equal(String(keyboard.type('}')), 'a {\n}|', language)
  }
})

test('switch 里的 case 和它下面的', async () => {
  for (const language of 'c cpp csharp dart groovy java javascript php tsx typescript'.split(' ')) {
    const u = unit(language), keyboard = new Keyboard(language, `${language === 'php' ? '<?php\n' : ''}switch (a) {|\n}`, u)
    for (const ch of '\ncase 1:\nb();\ncase 2:\ndefault:') (await keyboard.settle()).type(ch)
    assert.equal(String(keyboard).replace('<?php\n', ''), `switch (a) {\n${u}case 1:\n${u}${u}b();\n${u}case 2:\n${u}default:|\n}`, language)
  }
})

test('每种语言都有场景', () => {
  for (const name of LANGS) assert.ok(CASES[name], name)
})

/** 按一下回车，可以有好几个光标、选中的字 */
function enter(language: string, doc: string, ranges: [from: number, to: number][], unit = '  ') {
  return ready(language, doc, ranges, unit)()
}

/** 先把文档备好，叫返回的那个才按回车 */
function ready(language: string, doc: string, ranges: [from: number, to: number][], unit = '  ') {
  let state = EditorState.create({
    doc, selection: EditorSelection.create(ranges.map(([from, to]) => EditorSelection.range(from, to))),
    extensions: [editing(language), regions, indentUnit.of(unit), EditorState.tabSize.of(4), EditorState.allowMultipleSelections.of(true)],
  })
  const view = { get state() { return state }, dispatch: (tr: Transaction) => { state = tr.state } }
  return () => {
    if (!state.facet(keymap).flat().some((b) => b.key === 'Enter' && b.run!(view as unknown as EditorView))) insertNewlineAndIndent(view)
    return state
  }
}

test('几个光标一起回车，各缩进各的', () => {
  const state = enter('typescript', 'const a =\nif (b) {}\n  c()', [[9, 9], [18, 18], [25, 25]])
  assert.equal(state.doc.toString(), 'const a =\n  \nif (b) {\n  \n}\n  c()\n  ')
  assert.equal(state.selection.ranges.length, 3)
  assert.equal(enter('typescript', 'a({})\nb([])', [[3, 3], [9, 9]]).doc.toString(), 'a({\n  \n})\nb([\n  \n])')
})

test('选中一段再回车，删掉选中的再按剩下的缩进', () => {
  assert.equal(enter('typescript', 'const a = b + c', [[9, 15]]).doc.toString(), 'const a =\n  ')
  assert.equal(enter('typescript', 'a {\n  b\n}', [[3, 7]]).doc.toString(), 'a {\n  \n}')
})

test('空行上回车不会越缩越多，也不丢缩进', () => {
  assert.equal(enter('typescript', 'const a =\n  b\n\nc', [[14, 14]]).doc.toString(), 'const a =\n  b\n\n\nc')
  assert.equal(enter('typescript', 'a {\n  \n}', [[6, 6]]).doc.toString(), 'a {\n\n  \n}')
})

test('用制表符缩进的文件补制表符', () => {
  assert.equal(enter('typescript', '\tconst a =', [[10, 10]], '\t').doc.toString(), '\tconst a =\n\t\t')
  assert.equal(enter('python', '\tif a:', [[6, 6]], '\t').doc.toString(), '\tif a:\n\t\t')
  assert.equal(enter('java', '\tfoo({})', [[6, 6]], '\t').doc.toString(), '\tfoo({\n\t\t\n\t})')
})

test('粘贴多行，原来的缩进一个空格不动', () => {
  const pasted = 'const a =\n1\n      b\n}', state = EditorState.create({ extensions: [editing('typescript'), regions] })
  assert.equal(state.update(state.replaceSelection(pasted), { userEvent: 'input.paste' }).state.doc.toString(), pasted)
})

test('3 万行的文件，在最后回车不超过 50 毫秒', (t) => {
  const flat = 'a()\n'.repeat(30_000), chain = `a\n${'  .b()\n'.repeat(30_000)}`, open = `{\n${'  a\n'.repeat(30_000)}`
  // 只量按回车那一下，取中间的一次：建文档会赶上回收内存，别的测试也在抢 CPU，偶尔多出几十毫秒
  const usual = (language: string, doc: string) => {
    const at = doc.length
    enter(language, doc, [[at, at]])
    return [0, 1, 2, 3, 4].map(() => {
      const press = ready(language, doc, [[at, at]]), start = performance.now()
      press()
      return performance.now() - start
    }).sort((a, b) => a - b)[2]
  }
  for (const language of ['typescript', 'java', 'python', 'yaml', 'php']) {
    for (const [name, doc] of Object.entries({ '一行行的语句': `${flat}const a =`, '很长的链式调用': `${chain}  .c()`, '开头一个没关的括号': `${open}  b =` })) {
      const ms = usual(language, doc)
      t.diagnostic(`${language}，${name}：${ms.toFixed(1)} 毫秒`)
      assert.ok(ms < 50)
    }
  }
})
