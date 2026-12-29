// 页面到外壳的线：断了、漏了、没回应都要重连，不漏、不重、不乱
import assert from 'node:assert/strict'
import { test, type TestContext } from 'node:test'
import { Wire, type Socket } from '../src/wire.ts'

class FakeSocket implements Socket {
  onopen: Socket['onopen'] = null
  onmessage: Socket['onmessage'] = null
  onclose: Socket['onclose'] = null
  sent: string[] = []
  dropped = false
  send(line: string) { this.sent.push(line) }
  open() { this.onopen?.({}) }
  say(line: string) { this.onmessage?.({ data: new TextEncoder().encode(line).buffer }) }
  /** 不算对账的 */
  get lines() { return this.sent.filter((l) => !l.startsWith('0 ')) }
  get notes() { return this.sent.filter((l) => l.startsWith('0 ')).map((l) => JSON.parse(l.slice(2))) }
}

function setup(t: TestContext) {
  t.mock.timers.enable({ apis: ['setTimeout', 'setInterval', 'Date'] })
  const sockets: FakeSocket[] = [], heard: any[] = [], downs: boolean[] = []
  const wire = new Wire({
    dial: () => { const s = new FakeSocket(); sockets.push(s); return s },
    drop: (s) => { (s as FakeSocket).dropped = true },
  })
  wire.onmessage = (m) => heard.push(m.v)
  wire.onDown = (d) => downs.push(d)
  // 一次拨很久的话，中间新定的不会按时来
  const pass = (ms: number) => { for (let i = 0; i < ms; i += 50) t.mock.timers.tick(50) }
  return { wire, sockets, heard, downs, pass, last: () => sockets.at(-1)! }
}

test('没接上时发的先留着，接上按顺序发；对方说收到了的不再补', (t) => {
  const { wire, sockets, pass, last } = setup(t)
  wire.send({ m: 'a' })
  last().open()
  assert.deepEqual(last().lines, [])
  assert.equal(last().notes[0].try, 1)
  last().say('0 {"got":0,"sent":0}')
  wire.send({ m: 'b' })
  wire.send({ m: 'c' })
  assert.deepEqual(last().lines, ['1 {"m":"a"}', '2 {"m":"b"}', '3 {"m":"c"}'])
  last().say('0 {"got":1,"sent":0}')

  last().onclose!({ reason: 'Failed to fetch' })
  wire.send({ m: 'd' }) // 断着时打的字
  pass(100)
  assert.equal(sockets.length, 2)
  assert.ok(sockets[0]!.dropped)
  last().open()
  const [hello] = last().notes
  assert.deepEqual([hello.try, hello.got, hello.why, hello.page], [2, 0, 'Failed to fetch', sockets[0]!.notes[0].page])
  last().say('0 {"got":2,"sent":0}') // 第 2 条其实到了，只是没听到回应
  assert.deepEqual(last().lines, ['3 {"m":"c"}', '4 {"m":"d"}'])
})

test('收到的不重；发现漏了就重连，从漏的地方要起', (t) => {
  const { sockets, heard, pass, last } = setup(t)
  last().open()
  last().say('0 {"got":0,"sent":0}')
  last().say('1 {"v":1}')
  last().say('1 {"v":1}')
  last().say('3 {"v":3}')
  assert.deepEqual(heard, [1])
  pass(100)
  last().open()
  assert.equal(last().notes[0].got, 1)
  last().say('0 {"got":0,"sent":1}')
  last().say('2 {"v":2}')
  last().say('3 {"v":3}')
  assert.deepEqual(heard, [1, 2, 3])
  pass(200)
  assert.deepEqual(last().notes.at(-1), { got: 3 })
  // 漏的是最后几条，后面没有了，靠对账发现
  last().say('0 {"got":0,"sent":4}')
  pass(200)
  assert.equal(sockets.length, 3)
})

test('发出去几秒没回应就重连；大文件多等一会儿', (t) => {
  const { wire, sockets, pass, last } = setup(t)
  last().open()
  last().say('0 {"got":0,"sent":0}')
  wire.send({ m: 'x' })
  pass(4000)
  assert.equal(sockets.length, 1)
  pass(1200)
  assert.equal(sockets.length, 2)
  last().open()
  last().say('0 {"got":1,"sent":0}')
  wire.send({ d: 'x'.repeat(5e6) })
  pass(9000)
  assert.equal(sockets.length, 2)
  pass(3000)
  assert.equal(sockets.length, 3)
})

test('没动静时问一声，有回应就不动，没有就重连', (t) => {
  const { sockets, pass, last } = setup(t)
  last().open()
  last().say('0 {"got":0,"sent":0}')
  for (let i = 0; i < 3; i++) {
    pass(5000)
    assert.equal(last().notes.at(-1).ping, true)
    last().say('0 {"got":0,"sent":0}')
  }
  assert.equal(sockets.length, 1)
  pass(10_000)
  assert.equal(sockets.length, 1)
  pass(1000)
  assert.equal(sockets.length, 2)
})

test('一时连不上会一直试，间隔渐长；断久了才告诉用户', (t) => {
  const { sockets, downs, pass, last } = setup(t)
  last().open()
  last().say('0 {"got":0,"sent":0}')
  last().onclose!({ reason: '一' })
  pass(1000)
  assert.deepEqual(downs, [])
  for (let i = 0; i < 20; i++) { last().onclose?.({ reason: '二' }); pass(1000) }
  assert.deepEqual(downs, [true])
  assert.ok(sockets.length > 7 && sockets.length < 14, String(sockets.length))
  pass(3000)
  last().open()
  assert.equal(last().notes[0].why, '一；二')
  last().say('0 {"got":0,"sent":0}')
  assert.deepEqual(downs, [true, false])
})
