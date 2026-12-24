// 目录树里拖一行放进文件夹：什么时候是移动、什么时候是复制、什么时候不能放
import assert from 'node:assert/strict'
import { test } from 'node:test'
import './fake/hooks.ts'

const { putInto } = await import('../src/put.ts')
const { progress, size } = await import('../src/jobs.ts')
const FAR = 'ssh://me@far:22'
const file = { machine: '', path: '/w/a/f.txt', dir: false, root: false }
const folder = { machine: '', path: '/w/a', dir: true, root: false }

test('同一台上是移动，按着键是复制', () => {
  assert.equal(putInto(file, '', '/w/b', false), 'move')
  assert.equal(putInto(file, '', '/w/b', true), 'copy')
  assert.equal(putInto({ ...file, path: '/f.txt' }, '', '/w', false), 'move')
})

test('已经在里面的不用移，但可以在旁边复制一份', () => {
  assert.equal(putInto(file, '', '/w/a', false), '')
  assert.equal(putInto(file, '', '/w/a', true), 'copy')
  assert.equal(putInto({ ...file, path: '/f.txt' }, '', '/', false), '')
})

test('文件夹不能放进它自己里面，名字开头一样的可以', () => {
  for (const copy of [false, true]) {
    assert.equal(putInto(folder, '', '/w/a', copy), '')
    assert.equal(putInto(folder, '', '/w/a/里面', copy), '')
  }
  assert.equal(putInto(folder, '', '/w/ab', false), 'move')
})

test('不同机器之间总是复制，路径一样也行', () => {
  assert.equal(putInto(file, FAR, '/w/a', false), 'copy')
  assert.equal(putInto(folder, FAR, '/w/a/里面', false), 'copy')
  assert.equal(putInto({ ...folder, root: true }, FAR, '/w', false), 'copy')
})

test('工作台不能移走，可以复制', () => {
  assert.equal(putInto({ ...folder, root: true }, '', '/x', false), '')
  assert.equal(putInto({ ...folder, root: true }, '', '/x', true), 'copy')
})

test('传了多少', () => {
  assert.deepEqual([0, 1023, 1024, 12 << 20, 1.44 * 2 ** 30].map(size), ['0 B', '1023 B', '1.0 KB', '12 MB', '1.4 GB'])
  assert.equal(progress({ bytes: 5 << 20, total: 0 }), '已传 5.0 MB')
  assert.equal(progress({ bytes: 512, total: 1024 }), '50%，共 1.0 KB')
  assert.equal(progress({ bytes: 1024, total: 1024 }), '99%，共 1.0 KB') // 还要放到位，没真的完
})
