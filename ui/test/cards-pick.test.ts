// 该弹哪几张卡片：断线时写到一半的留着，连接卡片不和会话的编号混
import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Machine, SessionState } from '../src/bridge.ts'
import { pick } from '../src/cards-pick.ts'

const FAR = 'ssh://me@far:22'
const session = (sid: number, card: boolean, at = FAR) => ({ sid, at, card, alert: { kind: 'approval' } }) as SessionState
const machines = (state: Machine['state']) => [{ id: '', state: 'on' }, { id: FAR, state }] as Machine[]
const ids = (state: Machine['state'], list: SessionState[], writing = 0) => pick(list, machines(state), [{ n: 1, at: FAR, what: ['改登录'] }], (id) => id === writing).map((x) => x.id)

test('断线时只留下正在写回复的那张，连接卡片照弹', () => {
  assert.deepEqual(ids('on', [session(1, true), session(2, false)]), [1, -1])
  assert.deepEqual(ids('joining', [session(1, false), session(2, false)], 2), [2, -1])
  assert.deepEqual(ids('on', [session(2, false)], 2), [-1]) // 连着时外壳说不用弹了，就是处理过了
  assert.deepEqual(ids('off', [{ ...session(2, false), alert: undefined }], 2), [-1])
})
