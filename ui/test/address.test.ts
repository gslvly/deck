import assert from 'node:assert/strict'
import { test } from 'node:test'
import { parseAddress } from '../src/address.ts'

test('整串贴进来的地址拆得开', () => {
  const all: [string, object][] = [
    ['1.2.3.4', { host: '1.2.3.4' }],
    [' root@1.2.3.4:2222 ', { host: '1.2.3.4', user: 'root', port: 2222 }],
    ['ssh -p 2222 me@web-play.cn', { host: 'web-play.cn', user: 'me', port: 2222 }],
    ['ssh web-play.cn -lme -p22', { host: 'web-play.cn', user: 'me', port: 22 }],
    ['ssh://me@h:23/', { host: 'h', user: 'me', port: 23 }],
    ['you@corp@h', { host: 'h', user: 'you@corp' }],
    ['fe80::1', { host: 'fe80::1' }],
    ['[fe80::1]:22', { host: 'fe80::1', port: 22 }],
    ['h:99999', { host: 'h' }],
    ['', { host: '' }],
  ]
  for (const [text, want] of all) assert.deepEqual(parseAddress(text), want, text)
})
