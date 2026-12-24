// 断线后接回终端：收掉哪些、接回哪些，输出不乱、不漏、不重
import assert from 'node:assert/strict'
import { test } from 'node:test'
import { Inbox, rejoin } from '../src/rejoin.ts'

const kept = (...sids: number[]) => sids.map((sid) => ({ sid, ws: '/w', cwd: '/w' }))

test('不在了的收掉，其余按编号排', () => {
  assert.deepEqual(rejoin([1, 2, 3], kept(5, 3, 1)), { gone: [2], all: kept(1, 3, 5) })
  assert.deepEqual(rejoin([], kept(2)), { gone: [], all: kept(2) })
  assert.deepEqual(rejoin([1, 2], []), { gone: [1, 2], all: [] })
})

test('新开的终端：回应之前到的输出存着，开好了按顺序写', () => {
  const box = new Inbox()
  assert.ok(!box.take(1, 'a'))
  assert.ok(!box.take(1, 'b'))
  assert.deepEqual(box.open(1), ['a', 'b'])
  assert.ok(box.take(1, 'c'))
  assert.deepEqual(box.open(2), []) // 一个字都还没出
})

test('接回：从写到的地方补，等的时候到的排在后面，补过的不再写', () => {
  const box = new Inbox()
  box.open(1)
  assert.ok(box.take(1, 'abc', 3))
  assert.equal(box.hold(1), 3)
  assert.ok(!box.take(1, 'de', 5))
  assert.ok(!box.take(1, 'fg', 7))
  assert.deepEqual(box.open(1, 5), ['fg']) // 补来的已经到 5 了
  assert.ok(box.take(1, 'h', 8))
  assert.equal(box.hold(1), 8)
})

test('补到一半又断了：没写过的不算数，下次还从原来的地方补', () => {
  const box = new Inbox()
  box.open(1)
  box.take(1, 'abc', 3)
  box.hold(1)
  box.take(1, 'de', 5)
  assert.equal(box.hold(1), 3)
  assert.deepEqual(box.open(1, 5), [])
  assert.equal(box.hold(1), 5)
})

test('开好时存着的也算写过；收掉的从头来', () => {
  const box = new Inbox()
  box.take(1, 'ab', 2)
  assert.deepEqual(box.open(1), ['ab'])
  assert.equal(box.hold(1), 2)
  box.drop(1)
  assert.equal(box.hold(1), 0)
})

test('一台的终端都没了：它那段编号的存货清掉，别的机器的不动', () => {
  const box = new Inbox()
  box.take(1, '本机')
  box.take(1_000_001, '以前的')
  box.take(1_000_002, '还没等到回应的')
  box.forget(1_000_001)
  assert.deepEqual(box.open(1_000_001), [])
  assert.deepEqual(box.open(1_000_002), [])
  assert.deepEqual(box.open(1), ['本机'])
})
