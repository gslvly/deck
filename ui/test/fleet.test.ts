// 好几台机器在一个窗口里：各管各的会话，断开、重连、去掉一台不影响别的
import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { Bridge, Events, Machine } from '../src/bridge.ts'
import './fake/hooks.ts'
import type { TerminalView } from './fake/terminal.ts'

Object.assign(globalThis, { HTMLElement: class {}, document: { activeElement: null } })
const { Fleet } = await import('../src/fleet.ts')
const { Line } = await import('../src/line.ts')

const FAR = 'ssh://me@far:22', BASE = 1_000_000
const soon = () => new Promise((r) => setTimeout(r))

function setup() {
  const handlers = new Map<string, ((e: any) => void)[]>(), sent: any[] = []
  const waiting: { m: string; args: any; machine: string; resolve(v: any): void; reject(e: Error): void }[] = []
  const bridge = {
    on: (type: string, fn: (e: any) => void) => { handlers.set(type, [...(handlers.get(type) ?? []), fn]) },
    send: (m: string, args: object) => { sent.push({ m, ...args }) },
    call: (m: string, args: object, machine: string) => { const p = Promise.withResolvers<any>(); waiting.push({ m, args, machine, ...p }); return p.promise },
    abandon: (machine: string) => { for (const w of waiting.filter((w) => w.machine === machine)) w.reject(new Error('连接已断开')) },
  }
  const emit = <K extends keyof Events>(t: K, e: Events[K]) => handlers.get(t)?.forEach((fn) => fn(e))
  let tabs: number[] = []
  const box = { children: [] as unknown[], insertBefore() {} } as unknown as HTMLElement
  const fleet = new Fleet(bridge as unknown as Bridge, { trees: box, agents: box, terms: { contains: () => false } as unknown as HTMLElement, tabs: { show: (list: { sid: number }[]) => { tabs = list.map((s) => s.sid) } } as any }, () => {})
  /** 哪几台现在怎么样 */
  const state = (...machines: [id: string, state: Machine['state']][]) =>
    emit('state', { sessions: [], current: '', bar: true, machines: machines.map(([id, state]) => ({ id, label: id || '本机', kind: '', look: 0, state, text: '', undo: false, folded: false })) })
  /** 回应最早那个还没回的 spawn */
  const spawned = async (sid: number) => {
    const i = waiting.findIndex((w) => w.m === 'spawn'), [w] = waiting.splice(i, 1)
    w!.resolve({ sid, cwd: w!.args.cwd })
    await soon()
    return w!
  }
  const attached = async (d: string, at: number) => {
    const [w] = waiting.splice(waiting.findIndex((w) => w.m === 'attach'), 1)
    w!.resolve({ d, at, cols: 80, rows: 24, reset: false })
    await soon()
    return w!
  }
  const view = (sid: number) => fleet.holding(sid)!.sessions.find(sid)!.view as unknown as TerminalView
  return { fleet, emit, state, sent, waiting, spawned, attached, view, tabs: () => tabs }
}

/** 本机和一台服务器都连着，都有 /root，正在用服务器 */
async function both() {
  const x = setup(), { fleet, emit, state, spawned } = x
  state(['', 'on'], [FAR, 'joining'])
  emit('workspaces', { at: '', list: ['/root'] })
  emit('ready', { at: '', home: '', distro: '' })
  await soon()
  await spawned(1)
  emit('workspaces', { at: FAR, list: ['/root', '/srv'], current: '/root' })
  state(['', 'on'], [FAR, 'on'])
  emit('ready', { at: FAR, home: '', distro: '', keep: true, sessions: [] })
  await soon()
  fleet.go(fleet.get(FAR)!)
  await spawned(BASE + 1)
  return x
}

test('两台都有 /root：终端开在各自的机器上，标签不混', async () => {
  const { fleet, tabs, view, emit } = await both()
  assert.deepEqual(tabs(), [BASE + 1])
  assert.ok(view(BASE + 1).shown && !view(1).shown)
  emit('data', { sid: 1, d: 'a' })
  emit('data', { sid: BASE + 1, d: 'b', at: 1 })
  assert.deepEqual([view(1).written, view(BASE + 1).written], ['a', 'b'])
  fleet.activate(1)
  assert.equal(fleet.current.id, '')
  assert.deepEqual(tabs(), [1])
  assert.ok(view(1).shown && !view(BASE + 1).shown)
})

test('没去看的那台连上了，不替它开终端，也不把人拉过去', async () => {
  const { fleet, emit, state, waiting } = setup()
  state(['', 'on'], [FAR, 'on'])
  emit('workspaces', { at: FAR, list: ['/root'] })
  emit('ready', { at: FAR, home: '', distro: '', keep: true, sessions: [] })
  await soon()
  assert.equal(fleet.current.id, '')
  assert.ok(!waiting.some((w) => w.m === 'spawn'))
})

test('服务器断了又连上：接回原来的，补上输出；本机的标签照常', async () => {
  const { fleet, emit, attached, view, tabs } = await both()
  emit('data', { sid: BASE + 1, d: 'abc', at: 3 })
  fleet.go(fleet.get('')!)
  const mine = view(1), theirs = view(BASE + 1)
  emit('bridge-exit', { at: FAR, kept: true })
  emit('ready', { at: FAR, home: '', distro: '', keep: true, sessions: [{ sid: BASE + 1, ws: '/root', cwd: '/root' }] })
  await soon()
  const { args } = await attached('de', 5)
  assert.deepEqual(args, { sid: BASE + 1, at: 3 }) // 这个 at 是写到哪了，不能被机器的 id 盖掉
  assert.equal(theirs.written, 'abcde')
  assert.ok(view(1) === mine && mine.shown && !theirs.shown && !theirs.gone)
  assert.deepEqual(tabs(), [1])
})

test('本机断了重开：只重开本机的，不抢正在看的服务器', async () => {
  const { fleet, emit, spawned, view, tabs } = await both()
  const theirs = view(BASE + 1), old = view(1)
  emit('bridge-exit', { at: '' })
  emit('ready', { at: '', home: '', distro: '' })
  await soon()
  assert.ok(old.gone && !theirs.gone)
  const { args, machine } = await spawned(1)
  assert.deepEqual([args.at, args.ws, machine], ['', '/root', ''])
  assert.equal(fleet.current.id, FAR)
  assert.ok(theirs.shown && !view(1).shown)
  assert.deepEqual(tabs(), [BASE + 1])
})

test('去掉正在用的那台：回到本机，它的界面收掉；再连进来是新的一份', async () => {
  const { fleet, state, emit, view, tabs, waiting } = await both()
  const theirs = view(BASE + 1), reach = fleet.get(FAR)!.reach
  const lost = fleet.get(FAR)!.reach.line.call('list', { path: '/' }).then(() => '', (e: Error) => e.message)
  state(['', 'on'])
  assert.equal(await lost, '连接已断开')
  assert.ok(theirs.gone)
  assert.equal(fleet.current.id, '')
  assert.deepEqual(tabs(), [1])
  assert.ok(fleet.alone)

  fleet.meet(FAR) // 还没出现，出现了再切过去
  assert.equal(fleet.current.id, '')
  state(['', 'on'], [FAR, 'joining'])
  assert.equal(fleet.current.id, FAR)
  assert.equal(fleet.get(FAR)!.reach, reach) // 预览里没存的文件还指着它
  emit('workspaces', { at: FAR, list: ['/root'] })
  emit('ready', { at: FAR, home: '', distro: '', keep: true, sessions: [{ sid: BASE + 1, ws: '/root', cwd: '/root' }] })
  await soon()
  waiting.find((w) => w.m === 'attach')!.resolve({ d: '以前的', at: 9, cols: 80, rows: 24, reset: true })
  await soon()
  assert.equal(view(BASE + 1).written, '以前的')
  assert.ok(view(BASE + 1).shown && !waiting.some((w) => w.m === 'spawn'))
})

test('等着切过去的时候自己去了别处，就不再拉他', async () => {
  const { fleet, state } = await both()
  fleet.meet('later')
  fleet.activate(1)
  state(['', 'on'], [FAR, 'on'], ['later', 'joining'])
  assert.equal(fleet.current.id, '')
})

test('移除别的机器上的同名工作台，这台的不动', async () => {
  const { emit, view, fleet } = await both()
  emit('workspaces', { at: '', list: [] })
  assert.equal(fleet.holding(1), undefined)
  assert.ok(view(BASE + 1).shown)
  assert.equal(fleet.current.id, FAR)
})

test('发出去的带上是哪台，带会话编号的不带；只收自己的事件', () => {
  const sent: unknown[] = [], got: string[] = [], handlers: ((e: any) => void)[] = []
  const line = new Line({ on: (_t: any, fn: any) => { handlers.push(fn) }, send: (m: string, a?: object) => { sent.push([m, a]) }, call: async (m: string, a?: object, machine?: string) => { sent.push([m, a, machine]) } } as any, FAR)
  line.on('fs', (e) => got.push(e.path))
  line.send('watch', { path: '/a' })
  line.send('write', { sid: 1, d: 'x' })
  void line.call('attach', { sid: 1, at: 7 })
  assert.deepEqual(sent, [['watch', { at: FAR, path: '/a' }], ['write', { sid: 1, d: 'x' }], ['attach', { sid: 1, at: 7 }, FAR]])
  for (const e of [{ path: '本机的' }, { at: FAR, path: '它的' }, { at: '', path: '也是本机的' }]) handlers[0]!(e)
  assert.deepEqual(got, ['它的'])
})

test('没连着时先点了一个工作台，连上以后直接在里面开终端', async () => {
  const { fleet, emit, state, spawned } = setup()
  state(['', 'on'], [FAR, 'paused'])
  emit('workspaces', { at: FAR, list: ['/root', '/srv'], current: '/root' })
  const far = fleet.get(FAR)!
  fleet.go(far)
  far.sessions.workspace = '/srv'
  state(['', 'on'], [FAR, 'on'])
  emit('ready', { at: FAR, home: '', distro: '', keep: true, sessions: [] })
  await soon()
  await spawned(BASE + 1)
  assert.equal(far.sessions.active?.ws, '/srv')
})

test('外壳开的工人：多一个标签，不把人拉过去；秘书切过去才开', async () => {
  const { fleet, emit, spawned, tabs, view, sent, waiting } = await both()
  const here = fleet.get('')!
  let asked = 0
  here.sessions.onSecretary = () => { asked++ }
  emit('data', { sid: 5, d: '早到的' })
  emit('opened', { sid: 5, ws: '/root', cwd: '/root/api', role: 'worker' })
  assert.equal(fleet.current.id, FAR)
  assert.equal(view(5).written, '早到的')
  assert.ok(sent.some((m) => m.m === 'resize' && m.sid === 5))

  fleet.showSecretary()
  assert.equal(asked, 1)
  assert.deepEqual([fleet.current.id, tabs()], ['', []])
  emit('opened', { sid: 6, ws: 'deck:secretary', cwd: '/s', role: 'secretary' })
  assert.ok(view(6).shown)
  assert.deepEqual(tabs(), [6])
  fleet.showSecretary()
  assert.equal(asked, 1)
  emit('workspaces', { at: '', list: ['/root'] }) // 工作台变了不碍着它
  assert.ok(view(6).shown)
  fleet.show(here, '/root')
  assert.deepEqual(tabs(), [1, 5])

  // 后台断了再连上：工人和秘书不能变成普通终端重开
  emit('bridge-exit', { at: '' })
  emit('ready', { at: '', home: '', distro: '' })
  await soon()
  assert.equal(waiting.filter((w) => w.m === 'spawn').length, 1)
  await spawned(1)
  assert.deepEqual(tabs(), [1])
})
