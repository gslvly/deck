import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { isDeepStrictEqual } from 'node:util'
import { ChangeSet, Text } from '@codemirror/state'
import { Query } from 'web-tree-sitter'
import { Client } from '../src/highlight/client.ts'
import { Desk } from '../src/highlight/desk.ts'
import type { Document } from '../src/highlight/document.ts'
import { LANGUAGES } from '../src/highlight/languages.ts'
import { difference, Nested } from '../src/highlight/nested.ts'
import type { Colors, Request } from '../src/highlight/protocol.ts'
import { CATEGORIES, type Category, styleOf } from '../src/highlight/theme.ts'
import { colorsOf, grammars, openDocument } from '../tools/packs-node.mts'

const read = (path: string) => readFileSync(new URL(path, import.meta.url), 'utf8')
const SAMPLES: Record<string, string> = {
  go: read('../../shell/transfer.go'), typescript: read('../src/tree.ts'), vue: read('samples/member-list.vue'),
}
const whole = (text: string) => [{ from: 0, to: text.length }]

/** 每个字算哪一类 */
async function paint(language: string, text: string) {
  const document = openDocument(language, text), colors = expand(text.length, await colorsOf(document, whole(text)))
  document.destroy()
  return colors
}
function expand(length: number, runs: Uint32Array | undefined) {
  assert.ok(runs)
  const out: Category[] = Array(length).fill('none')
  for (let i = 0; i < runs.length; i += 3) out.fill(CATEGORIES[runs[i + 2]!]!, runs[i]!, runs[i + 1]!)
  return out
}
const colorAt = (text: string, colors: readonly Category[], context: string, word = context) => {
  const at = text.indexOf(context)
  assert.ok(at >= 0, context)
  return colors[at + context.indexOf(word)]
}

/** 固定的随机数，出错能重现 */
function randomFrom(seed: number) {
  return (below: number) => {
    seed = (seed * 1103515245 + 12345) & 0x7fffffff
    return (seed >> 8) % below
  }
}

test('每个语言包都能载入，规则和语法对得上', async () => {
  for (const name of Object.keys(LANGUAGES)) grammars.get(name)
  await grammars.settled()
  for (const name of Object.keys(LANGUAGES)) assert.ok(grammars.get(name), name)
})

test('同一个词有几条规则时听后面的', async () => {
  const go = 'package a\n\nfunc f() int { return len("x\\n") }\n', a = await paint('go', go)
  assert.equal(colorAt(go, a, 'package'), 'keyword')
  assert.equal(colorAt(go, a, 'func'), 'keyword')
  assert.equal(colorAt(go, a, 'return'), 'flow')
  assert.equal(colorAt(go, a, 'len'), 'function')
  assert.equal(colorAt(go, a, '\\n'), 'escape')
  const ts = 'const run = (x: number) => { return `a${x}b` }\n', b = await paint('typescript', ts)
  assert.equal(colorAt(ts, b, 'run'), 'definition')
  assert.equal(colorAt(ts, b, 'number'), 'type')
  assert.equal(colorAt(ts, b, '${x}', 'x'), 'none')
  assert.equal(colorAt(ts, b, 'b`'), 'string')
})

test('Vue 的模板、脚本、样式都有对的颜色', async () => {
  const text = SAMPLES.vue!, colors = await paint('vue', text)
  const cases: [string, string, string][] = [
    ['<section', 'section', 'type'], ['v-if="title"', 'title', 'none'], ['!shown.length', 'length', 'property'],
    ['+ 1">', '1', 'literal'], ['成员列表', '成员列表', 'comment'], ["pick(member); keyword = ''", 'pick', 'function'],
    ['async function pick', 'pick', 'definition'], ['if (member', 'if', 'flow'], ['member: Member', 'Member', 'type'],
    ['display: flex', 'display', 'property'], ['display: flex', 'flex', 'literal'], ['.members {', 'members', 'type'], ['// 和正文', '和', 'comment'],
  ]
  for (const [context, word, want] of cases) {
    assert.equal(colorAt(text, colors, context, word), want, context)
  }
})

test('带类型参数的调用，方法名是函数的颜色', async () => {
  const text = "document.querySelector<A>('a'); const x = await bridge.call<{}>('b'); !box.find<B>('c')\n", colors = await paint('typescript', text)
  for (const name of ['querySelector', 'call', 'find']) assert.equal(colorAt(text, colors, name), 'function', name)
})

test('Markdown 有粗体、斜体，代码块按写的语言染', async () => {
  const text = '# 标题 `a`\n\n**粗** *斜* ~~删~~\n\n> 引用一\n> 引用二\n\n```ts\nreturn 1\n```\n\n```没听过\nreturn 2\n```\n', colors = await paint('markdown', text)
  const cases: [string, string, string][] = [
    ['标题', '标题', 'definition'], ['`a`', 'a', 'string'], ['粗', '粗', 'bold'], ['斜', '斜', 'italic'], ['删', '删', 'strike'],
    ['> 引用一', '>', 'comment'], ['> 引用二', '>', 'comment'], ['return 1', 'return', 'flow'], ['return 2', 'return', 'none'],
  ]
  for (const [context, word, want] of cases) assert.equal(colorAt(text, colors, context, word), want, context)
  assert.equal(styleOf('#569CD6 bold'), 'color:#569CD6;font-weight:bold')
})

test('SCSS 的模块、占位、混入都认得', async () => {
  const text = read('samples/panel.scss'), colors = await paint('scss', text)
  const cases: [string, string, string][] = [
    ['common.$types', 'common', 'none'], ['common.$types', '$types', 'none'], ['map.deep-merge', 'map', 'none'], ['map.deep-merge', 'deep-merge', 'function'],
    ['color.mix(', 'mix', 'function'], ['!default', '!default', 'keyword'], ['rgba(0', 'rgba', 'function'], ['@include fade', 'fade', 'function'], ['fade.$time', '$time', 'none'],
    ['%card {', '%card', 'type'], ['-panel {', '-panel', 'type'], ['.#{$namespace}', '$namespace', 'none'], ['as *', 'as', 'keyword'], ['ease-in-out', 'ease-in-out', 'literal'],
  ]
  for (const [context, word, want] of cases) assert.equal(colorAt(text, colors, context, word), want, context)
})

test('C 的宏内容分得出数字、函数、字符串', async () => {
  const text = read('samples/limits.h')
  for (const language of ['c', 'cpp']) {
    const colors = await paint(language, text)
    const cases: [string, string, string][] = [
      ['MAX_ITEMS 128', '128', 'literal'], ['"demo"', 'demo', 'string'], ['/* 显示用 */', '显示用', 'comment'], ['0x2A', '0x2A', 'literal'], ['log_error(msg', 'log_error', 'function'],
      ['return -1', 'return', 'flow'], ['sizeof(int)))', 'sizeof', 'keyword'], ['->name', 'name', 'property'], ['struct item_st {', 'struct', 'keyword'],
    ]
    for (const [context, word, want] of cases) assert.equal(colorAt(text, colors, context, word), want, `${language} ${context}`)
  }
  // 没有分号的宏不会带坏后面的
  const document = openDocument('c', text)
  await colorsOf(document, whole(text))
  assert.ok(!/ERROR|MISSING/.test(document.dump()!))
  document.destroy()
})

test('Vue 里写 Less 用 Less 的规则', async () => {
  const text = read('samples/less-box.vue'), colors = await paint('vue', text)
  assert.equal(colorAt(text, colors, '// 盒子', '盒子'), 'comment')
  assert.equal(colorAt(text, colors, '@gap'), 'none')
  assert.equal(colorAt(text, colors, 'fade'), 'function')
})

test('JSON5 的写法、nginx 里嵌的 Lua 都认得', async () => {
  const json = "{ // 说明\n  name: 'a', n: +0x1F,\n}\n", a = await paint('json', json)
  assert.equal(colorAt(json, a, '说明'), 'comment')
  assert.equal(colorAt(json, a, 'name'), 'property')
  assert.equal(colorAt(json, a, "'a'"), 'string')
  assert.equal(colorAt(json, a, '0x1F'), 'literal')
  const nginx = 'location / {\n  content_by_lua_block {\n    if a then ngx.say("}") end\n  }\n  return 200;\n}\n', b = await paint('nginx', nginx)
  assert.equal(colorAt(nginx, b, 'if a', 'if'), 'flow')
  assert.equal(colorAt(nginx, b, 'say'), 'function')
  assert.equal(colorAt(nginx, b, 'return'), 'flow')
})

test('只查一段和查全部，颜色一样', async () => {
  for (const [language, text] of Object.entries(SAMPLES)) {
    const all = await paint(language, text), document = openDocument(language, text), random = randomFrom(7)
    for (let i = 0; i < 60; i++) {
      const from = random(text.length - 1), to = Math.min(text.length, from + 1 + random(800))
      assert.deepEqual(expand(text.length, document.colors([{ from, to }])).slice(from, to), all.slice(from, to), `${language} ${from}-${to}`)
    }
    document.destroy()
  }
})

/** 换掉整篇时只算差的那一段，和格式化、外面改了文件一样 */
const replaceWith = (from: string, to: string) => {
  const d = difference(from, to)
  return ChangeSet.of({ from: d.startIndex, to: d.oldEndIndex, insert: to.slice(d.startIndex, d.newEndIndex) }, from.length)
}

/** 从头算一遍，和增量的比：语法树、颜色一样不一样，代码有没有语法错误 */
function against(document: Document, language: string, text: string) {
  const fresh = openDocument(language, text), want = fresh.colors(whole(text)), got = document.colors(whole(text))
  const trees = new Set(document.dump()!.split('\n')), dump = fresh.dump()!
  fresh.destroy()
  return { same: dump.split('\n').every((t) => trees.has(t)) && isDeepStrictEqual(got, want), broken: /ERROR|MISSING/.test(dump) }
}

test('随机乱改几百次，增量算的和从头算的一样', async (t) => {
  for (const [language, original] of Object.entries(SAMPLES)) {
    const random = randomFrom(42), document = openDocument(language, original)
    let text = Text.of(original.split('\n')), compared = 0, different = 0
    const apply = (set: ChangeSet) => {
      document.change(ChangeSet.fromJSON(JSON.parse(JSON.stringify(set))))
      text = set.apply(text)
    }
    // 不把表情拆成两半，编辑框也不会
    const between = (at: number) => (/[\ud800-\udbff]$/.test(text.sliceString(Math.max(0, at - 1), at)) ? at + 1 : at)
    await colorsOf(document, whole(original))
    for (let i = 1; i <= 400; i++) {
      // 一次改一到三处：删一小截，再插一小截从原文里抄来的
      const changes = []
      for (let n = 1 + random(3), at = 0; n && at < text.length; n--) {
        const from = between(at + random(text.length - at)), to = between(Math.min(text.length, from + random(3) * random(12))), start = random(original.length)
        changes.push({ from, to, insert: random(4) ? original.slice(start, start + random(random(5) ? 6 : 80)) : ['\n', '中文', '😀', '"', '`', '}'][random(6)]! })
        at = to + 1
      }
      apply(ChangeSet.of(changes, text.length))
      // 有时攒几次再算，有时先只看一段，和真的一样
      if (random(3) === 0) continue
      if (random(2)) document.colors([{ from: random(text.length), to: text.length }])
      const { same, broken } = against(document, language, text.toString())
      compared++
      // 改坏了的代码，tree-sitter 自己增量和从头猜的偶尔就不一样，停手后重来一遍才一样；没坏的必须直接一样
      if (!same) {
        different++
        assert.ok(broken && document.settle(), `${language} 第 ${i} 次`)
        assert.ok(against(document, language, text.toString()).same, `${language} 第 ${i} 次停手后`)
      }
      if (i % 50) continue
      apply(replaceWith(text.toString(), original))
      assert.ok(against(document, language, original).same, `${language} 第 ${i} 次后改回原文`)
    }
    t.diagnostic(`${language} 比了 ${compared} 次，${different} 次不一样，都是改坏了的代码`)
    document.destroy()
  }
})

test('一个字一个字打出一句对的代码，每一步都和从头算的一样', async () => {
  const typed: Record<string, [after: string, code: string][]> = {
    go: [['import (', '\n\t"bytes"'], ['\n\n', 'func added(a int, b []string) (n int, err error) {\n\tfor i := range b { n += a * i }\n\treturn n, nil\n}\n\n']],
    typescript: [['\n\n', 'const added = async (x: Map<string, number[]>) => { await go(`a${x.size}b`, /[a-z]+/g) }\n']],
    vue: [
      ['<ul>', '\n      <li v-if="a > 1" :class="{ on: b }" @click="go(1)">{{ a ? 1 : \'x\' }}</li>'],
      ["ref('')", "\nconst added = ref<Record<string, number>>({ a: 1 })"], ['$gap: 8px;', '\n.added { &:hover { color: #fff; } }'],
    ],
  }
  for (const [language, places] of Object.entries(typed)) {
    let text = SAMPLES[language]!
    const document = openDocument(language, text)
    await colorsOf(document, whole(text))
    for (const [after, code] of places) {
      let at = text.indexOf(after) + after.length
      for (const char of code) {
        document.change(ChangeSet.of({ from: at, insert: char }, text.length))
        text = text.slice(0, at) + char + text.slice(at++)
        assert.ok(against(document, language, text).same, `${language} 打到 ${JSON.stringify(text.slice(at - 20, at))}`)
      }
      assert.ok(!against(document, language, text).broken, `${language} 打完应该没有语法错误`)
    }
    document.destroy()
  }
})

test('表情正好在两块的交界上，也读得对', async () => {
  const text = `const a = '${'x'.repeat(4084)}😀'; const b = 1\n`
  assert.equal(text.charCodeAt(4095) & 0xfc00, 0xd800)
  const colors = await paint('typescript', text)
  assert.equal(colorAt(text, colors, 'b = 1', '1'), 'literal')
  assert.equal(colorAt(text, colors, '😀'), 'string')
})

test('分开的几块可以拼起来当一段解析', () => {
  // 模拟 PHP 里被代码隔开的 HTML：字符串拆在两块里，单看哪块都不完整
  const text = '<p>{{ "a }}<b>{{ b" + 1 }}</b></p>', grammar = grammars.get('vue')!
  const query = new Query(grammar.parser.language!, '((interpolation (raw_text) @injection.content) (#set! injection.language "typescript") (#set! injection.combined))')
  const code = new Nested(grammars, { ...grammar, injections: query }, text), out = new Uint8Array(text.length)
  code.paint(0, text.length, out)
  const colors = [...out].map((c) => CATEGORIES[c]!)
  assert.equal(colorAt(text, colors, 'b" + 1', 'b'), 'string')
  assert.equal(colorAt(text, colors, '+ 1', '1'), 'literal')
  assert.equal(colorAt(text, colors, '<b>', 'b'), 'type')
  code.destroy()
})

test('算两段字差在哪', () => {
  assert.equal(difference('a😀b', 'a😁b').startIndex, 1)
  assert.deepEqual(difference('ab\ncd\nef', 'ab\ncXd\nef'), {
    startIndex: 4, oldEndIndex: 4, newEndIndex: 5,
    startPosition: { row: 1, column: 1 }, oldEndPosition: { row: 1, column: 1 }, newEndPosition: { row: 1, column: 2 },
  })
  assert.deepEqual(difference('a\nb\nc', 'c').oldEndPosition, { row: 2, column: 0 })
  assert.equal(difference('aa', 'aaa').newEndIndex, 3)
})

const sleep = (ms: number) => new Promise((done) => setTimeout(done, ms))

test('排着队的改动一起算，只回最新的；关掉后不再回', async () => {
  const sent: Colors[] = [], desk = new Desk(grammars, (c) => sent.push(c))
  const edit = (length: number) => ChangeSet.of({ from: 0, insert: 'x' }, length).toJSON()
  desk.receive({ type: 'open', id: 1, language: 'go', text: 'package a' })
  desk.receive({ type: 'view', id: 1, ranges: [{ from: 0, to: 9 }], cursors: [], line: 0 })
  desk.receive({ type: 'change', id: 1, version: 1, changes: edit(9) })
  desk.receive({ type: 'change', id: 1, version: 2, changes: edit(10) })
  desk.receive({ type: 'view', id: 1, ranges: [{ from: 0, to: 11 }], cursors: [], line: 0 })
  await sleep(20)
  assert.deepEqual(sent.map((c) => c.version), [2])
  desk.receive({ type: 'view', id: 1, ranges: [{ from: 0, to: 11 }], cursors: [], line: 0 })
  desk.receive({ type: 'close', id: 1 })
  await sleep(20)
  assert.equal(sent.length, 1)
})

test('停手后，有语法错误的重算一遍，没有的不动', async () => {
  const sent: Colors[] = [], desk = new Desk(grammars, (c) => sent.push(c))
  desk.receive({ type: 'open', id: 1, language: 'go', text: 'package a' })
  desk.receive({ type: 'view', id: 1, ranges: [{ from: 0, to: 9 }], cursors: [], line: 0 })
  const add = (version: number, at: number, insert: string) => desk.receive({ type: 'change', id: 1, version, changes: ChangeSet.of({ from: at, insert }, at).toJSON() })
  add(1, 9, 'b')
  await sleep(700)
  assert.equal(sent.length, 1)
  add(2, 10, ' {')
  await sleep(700)
  assert.deepEqual(sent.map((c) => c.version), [1, 2, 2])
})

test('编辑框都关了，过一会儿 Worker 结束；中间又打开就接着用', (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  let made = 0, ended = 0
  const said: Request['type'][] = []
  const client = new Client(() => { made++; return { postMessage: (r: Request) => said.push(r.type), terminate: () => { ended++ } } as unknown as Worker })
  client.open('go', '', () => {}).close()
  t.mock.timers.tick(5000)
  const second = client.open('go', '', () => {})
  t.mock.timers.tick(60_000)
  assert.deepEqual([made, ended], [1, 0])
  second.close()
  t.mock.timers.tick(60_000)
  assert.deepEqual([made, ended], [1, 1])
  assert.deepEqual(said, ['open', 'close', 'open', 'close'])
  client.open('go', '', () => {})
  assert.equal(made, 2)
})

test('Worker 崩了就扔掉，下次打开文件换个新的', () => {
  const made: { onerror?: (e: { message: string }) => void; ended?: boolean }[] = []
  const client = new Client(() => { const w = { postMessage() {}, terminate() { w.ended = true } } as (typeof made)[number]; made.push(w); return w as unknown as Worker })
  const { warn } = console
  console.warn = () => {}
  client.open('go', '', () => {})
  made[0]!.onerror!({ message: '内存用完了' })
  console.warn = warn
  assert.equal(made[0]!.ended, true)
  client.open('go', '', () => {}).close()
  assert.equal(made.length, 2)
  assert.ok(!made[1]!.ended)
})
