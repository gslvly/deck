// Mac 输入法：先到的字不丢也不重，切到英文时拼音里的空格去掉
import assert from 'node:assert/strict'
import { test, type TestContext } from 'node:test'
import { joinSyllables, macTyping } from '../src/mac-typing.ts'

function setup(t: TestContext) {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'] })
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

/** 打着 he llo 时切到英文，系统把它上屏 */
function land({ box, fire }: ReturnType<typeof setup>) {
  fire('compositionstart')
  fire('compositionupdate', { data: 'he llo' })
  box.value = 'he llo'
  fire('compositionend', { data: 'he llo' })
}

test('上屏以后系统又补报一遍，带不带空格都不再发', (t) => {
  for (const again of ['he llo', 'hello']) {
    const s = setup(t)
    land(s); s.tick()
    assert.equal(s.box.value, 'hello')
    s.box.value = ''
    s.insert(again)
    assert.deepEqual(s.sent, [])
    assert.equal(s.box.value, '')
    t.mock.timers.reset()
  }
})

test('刚上屏就紧跟着补报，框里也只留一份', (t) => {
  const s = setup(t)
  land(s); s.insert('he llo'); s.tick()
  assert.equal(s.box.value, 'hello')
  assert.deepEqual(s.sent, [])
})

test('上屏以后打别的照发，隔久了再来同样的字也照发', (t) => {
  const s = setup(t)
  land(s); s.tick()
  s.insert('，')
  t.mock.timers.tick(600)
  s.insert('hello')
  assert.deepEqual(s.sent, ['，', 'hello'])
})

test('还没上屏时按到 ⌘，不让 xterm 抢先发；平时照常给它', (t) => {
  const s = setup(t)
  s.fire('compositionstart'); s.down(91)
  assert.deepEqual(s.xterm, ['compositionstart'])
  s.fire('compositionend', { data: 'he llo' }); s.tick(); s.down(91)
  assert.deepEqual(s.xterm, ['compositionstart', 'compositionend', 'keydown'])
})

test('只去掉分音节的空格，选出来的词组不动', () => {
  assert.equal(joinSyllables('ni hao', 'ni hao'), 'nihao')
  assert.equal(joinSyllables('你hao\u2006ma', '你hao\u2006ma'), '你haoma')
  assert.equal(joinSyllables('New York', 'new york'), 'New York')
  assert.equal(joinSyllables('of course', 'of\u2006course'), 'of course')
  assert.equal(joinSyllables('你好', 'ni hao'), '你好')
})
