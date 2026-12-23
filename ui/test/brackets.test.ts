import assert from 'node:assert/strict'
import { test } from 'node:test'
import { ChangeSet, EditorSelection, EditorState } from '@codemirror/state'
import { brackets, setPairs } from '../src/highlight/brackets.ts'
import { count } from '../src/highlight/pairs.ts'
import { type Region, regions, setRegions } from '../src/highlight/regions.ts'
import { categoryIndex } from '../src/highlight/theme.ts'
import { colorsOf, openDocument } from '../tools/packs-node.mts'

/** | 是光标，给出配对的括号标上 « » 的样子 */
async function pair(language: string, marked: string) {
  const cursor = marked.indexOf('|'), text = marked.replace('|', ''), document = openDocument(language, text)
  await colorsOf(document, [{ from: 0, to: text.length }])
  const found = document.pair(cursor)
  document.destroy()
  return found && [...text].map((ch, i) => (found.includes(i) ? `«${ch}»` : ch)).join('')
}

test('括号配对不被字符串、注释、正则里的骗', async () => {
  const cases: [string, string, string | undefined][] = [
    ['go', 'func f() {|\n\ta := "}" // }\n}', 'func f() «{»\n\ta := "}" // }\n«}»'],
    ['go', 'func f() {\n\ta := "{"\n}|', 'func f() «{»\n\ta := "{"\n«}»'],
    ['typescript', 'f(|/[)]/, ")", `)${g(")")}`)', 'f«(»/[)]/, ")", `)${g(")")}`«)»'],
    ['typescript', '`${|a({ b: "}" })}`', '`$«{»a({ b: "}" })«}»`'],
    ['typescript', 'a = { b: [1, (2)|] }', 'a = { b: [1, «(»2«)»] }'],
    ['typescript', 'a = "(b [c])|"', 'a = "«(»b [c]«)»"'], // 字符串里面的互相配
    ['typescript', 'a = "(b"|)', undefined],
    ['typescript', 'f(")"|', undefined],
    ['typescript', 'a(|b', undefined],
    ['vue', '<template>\n  <p :a="f(|{ b: \')\' })">{{ g }}</p>\n</template>', '<template>\n  <p :a="f«(»{ b: \')\' }«)»">{{ g }}</p>\n</template>'],
    ['vue', '<script>\nf(() => {|\n  a = "}"\n})\n</script>', '<script>\nf(() => «{»\n  a = "}"\n«}»)\n</script>'],
    ['vue', '<template>{|{ a }}</template>', '<template>«{»{ a }«}»</template>'],
    ['vue', '<template>{{ a }|}</template>', '<template>{«{» a «}»}</template>'],
    ['vue', '<style>\na {| content: "}"; }\n</style>', '<style>\na «{» content: "}"; «}»\n</style>'],
  ]
  for (const [language, marked, want] of cases) assert.equal(await pair(language, marked), want, marked)
})

test('树上看不出来就数字符，字符串里外分开数', () => {
  const text = '( ")" )', colors = new Uint8Array(text.length).fill(categoryIndex('string')!, 2, 5)
  assert.equal(count(text, colors, 0), 6)
  assert.equal(count(text, colors, 6), 0)
  assert.equal(count(text, colors, 3), undefined)
  assert.equal(count('(]', new Uint8Array(2), 0), undefined)
})

test('光标走开就去掉框，打字时框跟着走', () => {
  let state = EditorState.create({ doc: 'f(a)', selection: EditorSelection.cursor(2), extensions: brackets })
  const pairs = () => state.field(brackets).pairs
  state = state.update({ effects: setPairs.of([[1, 3]]) }).state
  state = state.update({ changes: { from: 0, insert: 'gg' } }).state
  assert.deepEqual(pairs(), [[3, 5]])
  state = state.update({ selection: { anchor: 0 } }).state
  assert.deepEqual(pairs(), [])
  state = state.update({ selection: { anchor: 4 }, effects: setPairs.of([[3, 5]]) }).state
  state = state.update({ changes: { from: 5, to: 6 } }).state
  assert.deepEqual(pairs(), [])
})

test('嵌着的语言从哪到哪，改过之后也对', async () => {
  const text = '<template>\n  <p>{{ a }}</p>\n</template>\n<script>\nb\n</script>\n<style lang="scss">\na {}\n</style>\n', document = openDocument('vue', text)
  await colorsOf(document, [{ from: 0, to: text.length }])
  const at = () => { const found: Region[] = []; document.colors([{ from: 0, to: text.length }], found); return found.sort((a, b) => a.from - b.from).map((r) => [r.language, r.from]) }
  assert.deepEqual(at(), [['typescript', text.indexOf(' a }}')], ['javascript', text.indexOf('\nb')], ['scss', text.indexOf('\na {')]])
  document.change(ChangeSet.of({ from: 0, insert: '\n' }, text.length))
  assert.equal(at()[1]![1], text.indexOf('\nb') + 1)
  document.destroy()

  let state = EditorState.create({ doc: 'abcdef', extensions: regions })
  state = state.update({ effects: setRegions.of([{ from: 2, to: 4, language: 'go' }, { from: 4, to: 6, language: '' }]) }).state
  state = state.update({ changes: [{ from: 2, insert: 'x' }, { from: 4, insert: 'y' }, { from: 6, insert: 'z' }] }).state
  assert.deepEqual(state.field(regions).map((r) => state.sliceDoc(r.from, r.to)), ['xcdy', 'yef'])
})
