// 标题栏和右下角入口上那句话说得对不对
import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { SessionState } from '../src/bridge.ts'
import { urgent } from '../src/label.ts'
import { summary } from '../src/summary.ts'

type Kind = 'approval' | 'done'
const session = (run: boolean, kind?: Kind): Pick<SessionState, 'run' | 'alert'> => ({ run, alert: kind && { kind } })

const here = { label: 'Ubuntu', state: 'on' } as const

test('先说要人处理的：待审批、已完成、运行中', () => {
  const say = (...list: Parameters<typeof summary>[0]) => { const { state, text } = summary(list, here, true); return `${state} ${text}` }
  assert.equal(say(), 'idle Deck')
  assert.equal(say(session(false), session(false)), 'idle Deck') // 停在提示符上的、打开着没干活的智能体，都不算
  assert.equal(say(session(false), session(true), session(true)), 'busy 2 运行中')
  assert.equal(say(session(false, 'done'), session(true)), 'done 1 已完成')
  assert.equal(say(session(false, 'done'), session(false, 'approval'), session(true, 'approval')), 'approval 2 待审批')
  assert.deepEqual(summary([], { ...here, state: 'off' }, true), { state: 'off', text: '未连接' })
})

test('秘书在等用户连服务器：排在待审批后面，已完成前面', () => {
  assert.deepEqual(summary([session(false, 'done')], here, false, 1), { state: 'approval', text: '1 台等你连接' })
  assert.equal(summary([session(false, 'approval')], here, false, 1).text, '1 待审批')
})

test('有好几台机器时，说出正在用的是哪台；太长的截短', () => {
  const say = (label: string, state: 'on' | 'joining' | 'off' | 'paused' = 'on', ...list: Parameters<typeof summary>[0]) => summary(list, { label, state }, false).text
  assert.equal(say('edy'), 'edy')
  assert.equal(say('edy', 'off'), '未连接 edy')
  assert.equal(say('edy', 'joining'), '正在连接 edy')
  assert.equal(say('edy', 'paused'), '未连接 edy')
  assert.equal(say('edy', 'on', session(true)), '1 运行中')
  assert.equal(say('ssh://me@192.168.100.200:2222'), '192.168.100.200')
  assert.equal(say('me@build-01.internal.example.com'), 'build-01.intern…')
  // 正在用的断了，别的机器上有事找人，还是先说那件事；只是在跑就不说了
  assert.equal(say('edy', 'off', session(false, 'approval')), '1 待审批')
  assert.equal(say('edy', 'off', session(true)), '未连接 edy')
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
