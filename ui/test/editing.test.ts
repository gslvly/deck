import assert from 'node:assert/strict'
import { test } from 'node:test'
import { toggleComment } from '@codemirror/commands'
import { foldable } from '@codemirror/language'
import { rulesOf } from '../src/editing/rules.ts'
import { editing } from '../src/editing/index.ts'
import { LANGUAGES } from '../src/highlight/languages.ts'
import { LANGS } from '../src/syntax.ts'
import { grammars } from '../tools/packs-node.mts'
import { Keyboard } from './keyboard.ts'

type Case = [language: string, before: string, typed: string, after: string]
const unit = (language: string) => (language === 'go' || language === 'make' ? '\t' : language === 'python' || language === 'java' ? '    ' : '  ')
async function each(cases: Case[]) {
  for (const [language, before, typed, after] of cases) {
    const keyboard = new Keyboard(language, before, unit(language))
    for (const ch of typed) (await keyboard.settle()).type(ch)
    assert.equal(String(keyboard), after, `${language} ${JSON.stringify(before)} 打 ${JSON.stringify(typed)}`)
  }
}

test('认得的语言都有打字规则', () => {
  for (const name of LANGS) assert.ok(rulesOf(name), name)
  assert.equal(LANGS.size, 41)
})

test('有 JSX 的语法都写了哪里用 {/* */} 注释', async () => {
  for (const name of Object.keys(LANGUAGES)) grammars.get(name)
  await grammars.settled()
  for (const [name, pack] of Object.entries(LANGUAGES)) if (grammars.get(name)?.parser.language!.types.includes('jsx_element')) assert.ok(pack.regions, name)
})

test('每种语言的注释符号', () => {
  const want: Record<string, string> = {
    '// ': 'c cpp csharp dart go groovy java javascript json jsx kotlin less php proto rust scss swift tsx typescript',
    '# ': 'diff docker dotenv graphql ini make nginx powershell properties python ruby shellscript toml yaml',
    '-- ': 'lua sql', '@REM ': 'bat', '<!-- ': 'html markdown vue xml', '/* ': 'css',
  }
  assert.equal(Object.values(want).join(' ').split(' ').length, LANGS.size)
  for (const [mark, names] of Object.entries(want)) {
    for (const language of names.split(' ')) {
      const keyboard = new Keyboard(language, 'a|b').run(toggleComment)
      assert.ok(String(keyboard).startsWith(mark), `${language} ${keyboard}`)
      assert.equal(String(keyboard.run(toggleComment)).replace('|', ''), 'ab', language)
    }
  }
  assert.ok(String(new Keyboard('ini', 'a|', '  ', editing('ini', '/x/a.ini')).run(toggleComment)).startsWith('; '))
})

test('Vue、JSX 里按光标所在的那段注释', async () => {
  const comment = async (language: string, text: string) => String((await new Keyboard(language, text).settle()).run(toggleComment)).replace('|', '')
  const vue = (script: string, template: string, style: string) => `<script setup>\n${script}\n</script>\n<template>\n${template}\n</template>\n<style>\n${style}\n</style>\n`
  assert.equal(await comment('vue', vue('a|()', '<p>', 'a {}')), vue('// a()', '<p>', 'a {}'))
  assert.equal(await comment('vue', vue('a()', '<p>|{{ a }}</p>', 'a {}')), vue('a()', '<!-- <p>{{ a }}</p> -->', 'a {}'))
  assert.equal(await comment('vue', vue('a()', '<p>', 'a| {}')), vue('a()', '<p>', '/* a {} */'))
  assert.equal(await comment('vue', '<style lang="scss">\na| {}\n</style>'), '<style lang="scss">\n// a {}\n</style>')
  assert.equal(await comment('javascript', 'const a = (\n  <div>\n    <b|/>\n  </div>\n)'), 'const a = (\n  <div>\n    {/* <b/> */}\n  </div>\n)')
  assert.equal(await comment('javascript', 'const a = (\n  <div>{x.map(() => {\n    foo|()\n  })}</div>\n)'), 'const a = (\n  <div>{x.map(() => {\n    // foo()\n  })}</div>\n)')
})

test('自动补括号和引号', () => each([
  ['typescript', '|', '([{', '([{|}])'],
  ['typescript', '|', '()', '()|'],
  ['typescript', '|x', '(', '(|x'],
  ['typescript', 'a = |', '"abc"', 'a = "abc"|'],
  ['typescript', 'a = "abc.|', '"', 'a = "abc."|'],
  ['typescript', 'a = ""|', '"', 'a = """|'],
  ['typescript', 'a = "x |"', "'", `a = "x '|'"`],
  ['typescript', 'a = `\nx.|\n`', '`', 'a = `\nx.`|\n`'],
  ['typescript', '|"abc"', '"', '"|""abc"'],
  ['typescript', "// don|", "'", "// don'|"],
  ['python', '|', '"""a', '"""a|"""'],
  ['python', 'r|', '"""', 'r"""|"""'],
  ['go', '|', '"""', '"""|'],
  ['rust', 'let c = |', "'x'", "let c = 'x'|"],
  ['json', '|', '(', '(|'],
  ['vue', '<p :a=|>', '"x"', '<p :a="x"|>'],
  ['vue', '<p a="b/|', '"', '<p a="b/"|'],
]))

test('补上结束标签', () => each([
  ['html', '<div|', '>', '<div>|</div>'],
  ['html', '<input|', '>', '<input>|'],
  ['html', '<div a="x|', '>', '<div a="x>|'],
  ['html', '<div|</div>', '>', '<div>|</div>'],
  ['html', '<div>\n  <div|\n</div>', '>', '<div>\n  <div>|</div>\n</div>'],
  ['html', '<ul><li>a|', '</', '<ul><li>a</li>|'],
  ['html', '<div>|</div>', '\n', '<div>\n  |\n</div>'],
  ['html', '<br/>|</div>', '\n', '<br/>\n|</div>'],
  ['xml', '<a><b/>|', '</', '<a><b/></a>|'],
  ['vue', '<template>\n  <my-a :b="c > d" @click="() => e"|\n</template>', '>', '<template>\n  <my-a :b="c > d" @click="() => e">|</my-a>\n</template>'],
  ['vue', '<script>\nif (a <b|)\n</script>', '>', '<script>\nif (a <b>|)\n</script>'],
  ['typescript', 'const a: Map<string|', '>', 'const a: Map<string>|'],
  ['tsx', 'return <Foo a={() => { b() }} b="x"|', '>', 'return <Foo a={() => { b() }} b="x">|</Foo>'],
  ['jsx', 'a = <|', '>', 'a = <>|</>'],
  ['jsx', 'if (a <b|)', '>', 'if (a <b>|)'],
  ['jsx', 'useState<string|', '>', 'useState<string>|'],
]))

test('Markdown 接着写列表和引用', () => each([
  ['markdown', '- a|', '\nb\n\n', '- a\n- b\n|'],
  ['markdown', '1. a|\n2. b\n3. c', '\n', '1. a\n2. |\n3. b\n4. c'],
  ['markdown', '- [x] a|', '\n', '- [x] a\n- [ ] |'],
  ['markdown', '> a|', '\n', '> a\n> |'],
  ['markdown', '- a\n  - b\n  - |', '\n', '- a\n  - b\n- |'],
  ['markdown', '- a\n\n- b|', '\n', '- a\n\n- b\n\n- |'],
  ['markdown', '- |', '\b', '|'],
  ['markdown', '```\n- a|\n```', '\n', '```\n- a\n|\n```'],
  ['markdown', '**a**|', '\n', '**a**\n|'],
]))

test('能收起的行', () => {
  const fold = (language: string, text: string) => {
    const { state } = new Keyboard(language, text), line = state.doc.line(1), r = foldable(state, line.from, line.to)
    return r && state.sliceDoc(0, r.from) + '…' + state.sliceDoc(r.to)
  }
  assert.equal(fold('go', 'func f() {\n\ta\n\n\tb\n}\nx'), 'func f() {…}\nx')
  assert.equal(fold('python', 'def f():\n    a\n\nb'), 'def f():…\n\nb')
  assert.equal(fold('markdown', '# a\n\nb\n## c\nd\n\n# e'), '# a…\n\n# e')
  assert.equal(fold('go', 'a\nb'), null)
})
