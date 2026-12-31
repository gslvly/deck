// Mac 输入法：先到的字不丢也不重，切到英文时拼音里的空格去掉
import assert from 'node:assert/strict'
import { test, type TestContext } from 'node:test'
import { joinSyllables, macTyping } from '../src/mac-typing.ts'

function setup(t: TestContext) {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const root = new EventTarget(), box = { value: '' }, sent: string[] = [], xterm: string[] = []
  macTyping(root as HTMLElement, box as HTMLTextAreaElement, (d) => sent.push(d), () => { box.value = '' })
  /** 先过外层，没被拦下的才算到了 xterm */
  const fire = (type: string, more = {}) => {
    const e = Object.assign(new Event(type), more)
    Object.defineProperty(e, 'target', { value: box })
    root.dispatchEvent(e)
    if (!e.cancelBubble) xterm.push(type)
  }
  const down = (keyCode: number) => fire('keydown', { keyCode })
  const insert = (data: string) => { box.value += data; fire('input', { inputType: 'insertText', data }) }
  return { box, sent, xterm, fire, down, insert, tick: () => t.mock.timers.tick(1) }
}

test('按着 Shift 打符号，第一下就发，xterm 不会再发一遍', (t) => {
  const { box, sent, xterm, down, insert, tick } = setup(t)
  down(16); tick()
  for (const c of '！？') { insert(c); down(229); tick() }
  assert.deepEqual(sent, ['！', '？'])
  assert.deepEqual(xterm, ['keydown'])
  assert.equal(box.value, '')
})

test('上一个键还没松就打下一个，也不丢', (t) => {
  const { sent, down, insert, tick } = setup(t)
  down(32); tick()
  insert('，'); down(229); insert('。'); down(229); tick()
  assert.deepEqual(sent, ['，', '。'])
})

test('xterm 自己发的键不插手', (t) => {
  const { sent, xterm, down, insert } = setup(t)
  down(65); insert('A')
  assert.deepEqual(sent, [])
  assert.deepEqual(xterm, ['keydown', 'input'])
})

test('打着拼音切到英文，空格去掉；前面剩的字不动', (t) => {
  const { box, fire, tick } = setup(t)
  box.value = 'a b'
  fire('compositionstart')
  fire('compositionupdate', { data: 'he\u2006llo' })
  box.value = 'a bhe\u2006llo'
  fire('compositionend'); tick()
  assert.equal(box.value, 'a bhello')
})

test('刚上屏时跟着进来的标点留给 xterm 一起取', (t) => {
  const { box, sent, xterm, fire, insert, tick } = setup(t)
  fire('compositionstart')
  box.value = '你好'
  fire('compositionend'); insert('，')
  assert.deepEqual(sent, [])
  assert.ok(!xterm.includes('input'))
  tick()
  assert.equal(box.value, '你好，')
})

test('只去掉分音节的空格，选出来的词组不动', () => {
  assert.equal(joinSyllables('ni hao', 'ni hao'), 'nihao')
  assert.equal(joinSyllables('你hao\u2006ma', '你hao\u2006ma'), '你haoma')
  assert.equal(joinSyllables('New York', 'new york'), 'New York')
  assert.equal(joinSyllables('of course', 'of\u2006course'), 'of course')
  assert.equal(joinSyllables('你好', 'ni hao'), '你好')
})
