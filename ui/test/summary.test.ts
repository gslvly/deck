// 标题栏和右下角入口上那句话说得对不对
import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { SessionState } from '../src/bridge.ts'
import { urgent } from '../src/label.ts'
import { summary } from '../src/summary.ts'

type Kind = 'approval' | 'done'
const session = (run: boolean, kind?: Kind): Pick<SessionState, 'run' | 'alert'> => ({ run, alert: kind && { kind } })

test('先说要人处理的：待审批、已完成、运行中', () => {
  const say = (...list: Parameters<typeof summary>[0]) => { const { state, text } = summary(list, true); return `${state} ${text}` }
  assert.equal(say(), 'idle Deck')
  assert.equal(say(session(false), session(false)), 'idle Deck') // 停在提示符上的、打开着没干活的智能体，都不算
  assert.equal(say(session(false), session(true), session(true)), 'busy 2 运行中')
  assert.equal(say(session(false, 'done'), session(true)), 'done 1 已完成')
  assert.equal(say(session(false, 'done'), session(false, 'approval'), session(true, 'approval')), 'approval 2 待审批')
  assert.equal(summary([session(false, 'approval')], false).text, '未连接')
})

test('经 SSH 连的，说出是哪台；太长的截短', () => {
  assert.equal(summary([], true, 'edy').text, 'edy')
  assert.equal(summary([], false, 'edy').text, '未连接 edy')
  assert.equal(summary([session(true)], true, 'edy').text, '1 运行中')
  assert.equal(summary([], true, 'ssh://me@192.168.100.200:2222').text, '192.168.100.200')
  assert.equal(summary([], true, 'me@build-01.internal.example.com').text, 'build-01.intern…')
})

test('几个会话合起来亮哪盏灯：最要紧的那种；这种的都没动静了才算安静', () => {
  const s = (kind: Kind | 'busy' | '', quiet = false): Parameters<typeof urgent>[0][number] => ({ run: kind === 'busy', quiet, alert: kind === 'approval' || kind === 'done' ? { kind } : undefined })
  assert.equal(urgent([]), '')
  assert.equal(urgent([s('', true)]), '')
  assert.equal(urgent([s('busy'), s('busy', true)]), 'busy')
  assert.equal(urgent([s('', false), s('busy', true)]), 'busy quiet')
  assert.equal(urgent([s('busy'), s('done', true), s('approval', true)]), 'approval quiet')
  assert.equal(urgent([s('approval', true), s('approval')]), 'approval')
})
