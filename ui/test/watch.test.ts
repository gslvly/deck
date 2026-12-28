import assert from 'node:assert/strict'
import { test } from 'node:test'
import { Line } from '../src/line.ts'
import { DirWatch } from '../src/watch.ts'

function setup() {
  const handlers: ((e: { at?: string; path: string }) => void)[] = []
  const sent: [string, any][] = []
  const line = new Line({
    on: (_t: any, fn: any) => { handlers.push(fn) },
    send: (m: string, args?: object) => { sent.push([m, args]) },
    call: async () => { throw new Error('unused') },
  } as any, '')
  const watch = new DirWatch(line)
  const emit = (path: string) => handlers.forEach((fn) => fn({ at: '', path }))
  return { watch, sent, emit }
}

test('收到 fs 事件只通知订阅者，不拆建 watch', () => {
  const { watch, sent, emit } = setup()
  let hits = 0
  const fn = () => { hits++ }
  watch.add('/a', fn)
  assert.deepEqual(sent, [['watch', { at: '', path: '/a' }]])

  sent.length = 0
  emit('/a')
  assert.equal(hits, 1)
  assert.deepEqual(sent, [])

  watch.renew('/a')
  assert.equal(hits, 2)
  assert.deepEqual(sent, [
    ['unwatch', { at: '', path: '/a' }],
    ['watch', { at: '', path: '/a' }],
  ])

  sent.length = 0
  watch.remove('/a', fn)
  assert.deepEqual(sent, [['unwatch', { at: '', path: '/a' }]])
})

test('同目录多个订阅者只登记一次，全部退订才 unwatch', () => {
  const { watch, sent, emit } = setup()
  let a = 0, b = 0
  const fa = () => { a++ }, fb = () => { b++ }
  watch.add('/x', fa)
  watch.add('/x', fb)
  assert.deepEqual(sent, [['watch', { at: '', path: '/x' }]])

  emit('/x')
  assert.deepEqual([a, b], [1, 1])

  sent.length = 0
  watch.remove('/x', fa)
  assert.deepEqual(sent, [])
  emit('/x')
  assert.deepEqual([a, b], [1, 2])

  watch.remove('/x', fb)
  assert.deepEqual(sent, [['unwatch', { at: '', path: '/x' }]])
})
