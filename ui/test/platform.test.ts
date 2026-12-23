import assert from 'node:assert/strict'
import { test } from 'node:test'
import { command, keyName, tabCommand } from '../src/platform.ts'

const keys = (...on: string[]) => ({ ctrlKey: on.includes('ctrl'), metaKey: on.includes('meta'), shiftKey: on.includes('shift'), altKey: on.includes('alt') })

test('Windows 用 Ctrl，Mac 用 ⌘', () => {
  assert.ok(command(keys('ctrl'), false) && !command(keys('meta'), false) && !command(keys('ctrl', 'shift'), false))
  assert.ok(command(keys('meta'), true) && !command(keys('ctrl'), true) && !command(keys('meta', 'shift'), true))
})

test('管标签的键，Mac 上不带 Shift，Ctrl 都留给终端', () => {
  assert.ok(tabCommand(keys('ctrl', 'shift'), false) && !tabCommand(keys('ctrl'), false))
  assert.ok(tabCommand(keys('meta'), true) && !tabCommand(keys('ctrl', 'shift'), true))
  assert.equal(keyName('T', true, false), 'Ctrl+Shift+T')
  assert.equal(keyName('T', true, true), '⌘T')
  assert.equal(keyName('S', false, false), 'Ctrl+S')
})
