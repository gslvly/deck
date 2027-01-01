// 打着拼音切到英文：只去掉分音节的空格
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { joinSyllables, pinyin } from '../src/pinyin.ts'

test('上屏的那一下去掉空格，别的时候发的不动', async () => {
  const root = new EventTarget(), sent: string[] = [], fix = pinyin(root as HTMLElement)
  // 终端在 compositionend 里当场发
  root.addEventListener('compositionend', (e) => sent.push(fix((e as CompositionEvent).data)))
  const fire = (type: string, data = '') => root.dispatchEvent(Object.assign(new Event(type), { data }))
  const land = (preedit: string, text: string) => { fire('compositionstart'); fire('compositionupdate', preedit); fire('compositionend', text) }
  land('he llo', 'he llo')
  land('ni hao', '你好')
  land('he llo', 'he llo')
  await new Promise((r) => setTimeout(r, 1))
  sent.push(fix('he llo')) // 粘贴进来的
  assert.deepEqual(sent, ['hello', '你好', 'hello', 'he llo'])
})

test('只去掉分音节的空格，选出来的词组不动', () => {
  assert.equal(joinSyllables('ni hao', 'ni hao'), 'nihao')
  assert.equal(joinSyllables('你hao\u2006ma', '你hao\u2006ma'), '你haoma')
  assert.equal(joinSyllables('New York', 'new york'), 'New York')
  assert.equal(joinSyllables('of course', 'of\u2006course'), 'of course')
  assert.equal(joinSyllables('你好', 'ni hao'), '你好')
})
