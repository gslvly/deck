// 隐藏输入框里剩下的字：发完就清，打拼音时不碰
import assert from 'node:assert/strict'
import { test, type TestContext } from 'node:test'
import { sweepTyped } from '../src/typed-rest.ts'

function setup(t: TestContext) {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const box = Object.assign(new EventTarget(), { value: '' }), sent: string[] = []
  // 照 xterm 6.0.0 的取法：开始时记下位置，结束后等 0 毫秒，从那儿往后取
  let start = 0
  box.addEventListener('compositionstart', () => { start = box.value.length })
  box.addEventListener('compositionend', () => { const from = start; setTimeout(() => sent.push(box.value.substring(from)), 0) })
  const clear = sweepTyped(box as unknown as HTMLTextAreaElement)
  const fire = (type: string, more = {}) => box.dispatchEvent(Object.assign(new Event(type), more))
  const type = (s: string) => { box.value += s; fire('input') }
  /** 微软拼音：上屏时整个框都换成打出来的字 */
  const pinyin = (word: string) => {
    fire('keydown', { keyCode: 229 })
    fire('compositionstart')
    box.value = word
    fire('input')
    fire('compositionend')
  }
  return { box, sent, clear, fire, type, pinyin, tick: () => t.mock.timers.tick(1) }
}

test('先打了空格、上一个词刚上屏，后面的汉字都不会少', (t) => {
  const { box, sent, type, pinyin, tick } = setup(t)
  type(' '); type(' '); type(' ')
  tick()
  pinyin('你是'); tick()
  pinyin('谁'); tick()
  assert.deepEqual(sent, ['你是', '谁'])
  assert.equal(box.value, '')
})

test('右键把选中的整段放进了框里，马上能清掉', (t) => {
  const { box, sent, clear, pinyin, tick } = setup(t)
  box.value = '选中的一大段'
  clear()
  pinyin('好'); tick()
  assert.deepEqual(sent, ['好'])
})

test('正在打拼音时不清', (t) => {
  const { box, clear, fire, type, tick } = setup(t)
  type(' ')
  fire('compositionstart')
  box.value = 'ni'
  fire('input'); tick(); clear()
  assert.equal(box.value, 'ni')
})

test('输入法刚接手一个键时先不清，等这个字进来再清', (t) => {
  const { box, fire, type, tick } = setup(t)
  type('，')
  fire('keydown', { keyCode: 229 }); tick()
  assert.equal(box.value, '，')
  type('。'); tick()
  assert.equal(box.value, '')
})
