// 光怎么动：弹簧、光丝的亮暗快慢、目录树里那根线走的路、光点飞到哪
import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { SessionState } from '../src/bridge.ts'
import { whereabouts, type Grain } from '../src/light/dust.ts'
import { LAP } from '../src/light/picture.ts'
import { route, smooth } from '../src/light/route.ts'
import { Spring } from '../src/light/spring.ts'
import { hue, type Thread, threadsOf, Weave } from '../src/light/weave.ts'

const run = (step: (dt: number) => unknown, seconds: number, fps = 60) => { for (let i = 0; i < Math.round(seconds * fps); i++) step(1 / fps) }
const near = (a: number, b: number, off: number, what = '') => assert.ok(Math.abs(a - b) <= off, `${what} ${a} 和 ${b} 差得太多`)

test('弹簧：帧率高低走的路一样，到了就停', () => {
  const at = (fps: number) => { const s = new Spring(0); s.target = 100; run((dt) => s.step(dt), 0.1, fps); return s.value }
  near(at(60), at(240), 0.01, '60 帧和 240 帧')
  near(at(30), at(240), 0.01, '30 帧和 240 帧')
  const s = new Spring(0)
  s.target = 100
  let most = 0
  run((dt) => { s.step(dt); most = Math.max(most, s.value) }, 1)
  assert.equal(s.value, 100)
  assert.ok(most <= 100, '不回弹的不该冲过头')
  assert.equal(s.step(1 / 60), false)
})

test('弹簧：会回弹的来回晃，越晃越小；路上换目标不会跳', () => {
  const s = new Spring(10, 26, 0.12), seen: number[] = []
  s.target = 0
  run((dt) => { s.step(dt); seen.push(s.value) }, 2)
  const low = Math.min(...seen), later = Math.max(...seen.slice(seen.indexOf(low)))
  assert.ok(low < -5 && later > 2 && later < -low, `晃得不对：${low.toFixed(1)}、${later.toFixed(1)}`)
  const t = new Spring(0)
  t.target = 100
  run((dt) => t.step(dt), 0.08)
  const before = t.value
  t.target = -100
  t.step(1 / 240)
  assert.ok(t.value > before, '刚换目标时还带着原来的冲劲')
})

const threads = (...kinds: Thread['kind'][]): Thread[] => kinds.map((kind, i) => ({ id: i + 1, kind }))
function weave(list: Thread[], seconds = 3) {
  const w = new Weave()
  w.sync(list)
  run((dt) => w.step(dt), seconds)
  return w
}
const strand = (w: Weave, i = 0) => w.strands[i]!

test('真的在运行的、有事找人的才有光丝', () => {
  const s = (sid: number, run: boolean, kind?: 'approval' | 'done', quiet = false): Pick<SessionState, 'sid' | 'run' | 'alert' | 'quiet'> => ({ sid, run, quiet, alert: kind && { kind } })
  const all = threadsOf([s(1, false), s(2, true), s(3, false, 'approval', true), s(4, false, 'done'), s(5, true, undefined, true)])
  assert.deepEqual(all.map((t) => `${t.id} ${t.kind}${t.quiet ? ' 静' : ''}`), ['2 busy', '3 approval 静', '4 done', '5 busy 静'])
  assert.deepEqual([1, 2, 3].map(hue).sort(), [0, 1, 2], '挨着开的几个会话颜色不同')
})

test('一个会话都没在忙：留一根静的，画完就停，不再花显卡', () => {
  const w = weave([])
  assert.equal(w.strands.length, 1)
  assert.equal(w.step(1 / 60), false)
  assert.ok(weave(threads('done')).step(1 / 60) === false, '已完成也是静的')
  for (const kind of ['busy', 'approval'] as const) assert.ok(weave(threads(kind)).step(1 / 60), `${kind} 该一直在动`)
})

test('有一阵没动静了：颜色还在，静成一根更亮的线，停下；有动静了接着流', () => {
  for (const kind of ['busy', 'approval'] as const) {
    const w = weave(threads(kind)), { tint, presence } = strand(w), calm = threads(kind).map((t) => ({ ...t, quiet: true }))
    w.sync(calm)
    w.feed(1, 5000) // 外壳还没说醒，先不算
    run((dt) => w.step(dt), 8)
    assert.equal(w.step(1 / 60), false, `${kind} 该停了`)
    assert.ok(strand(w).energy < 0.01 && strand(w).presence > presence)
    assert.deepEqual(strand(w).tint.map((v) => v.toFixed(2)), tint.map((v) => v.toFixed(2)))
    w.sync(threads(kind))
    assert.ok(w.step(1 / 60))
    assert.equal(w.strands.length, 1, '还是同一束，不是换了一束')
  }
})

test('终端输出得越多摆得越厉害，停了就慢慢静下来', () => {
  const w = weave(threads('busy')), rest = strand(w).energy
  for (let i = 0; i < 40; i++) { w.feed(1, 2000); w.step(1 / 60) }
  const loud = strand(w).energy
  assert.ok(loud > rest * 2 && loud <= 1, `${rest} → ${loud}`)
  run((dt) => w.step(dt), 8)
  near(strand(w).energy, rest, 0.02, '安静以后')
})

test('有人在等时别的都暗下去；说完了会亮回来', () => {
  const w = weave(threads('busy', 'approval')), busy = () => w.strands.find((s) => s.seed === strand(weave(threads('busy'))).seed)!.presence
  const dim = busy()
  assert.ok(dim < 0.35, `还有 ${dim}`)
  w.sync(threads('busy', 'busy'))
  run((dt) => w.step(dt), 2)
  assert.ok(busy() > dim * 2)
})

test('左边那个圈只由最要紧的那种会话来亮，颜色不混', () => {
  const lit = (...kinds: Thread['kind'][]) => weave(threads(...kinds)).strands.map((s) => (s.mark > 0.5 ? 1 : 0))
  assert.deepEqual(lit(), [1])
  assert.deepEqual(lit('busy', 'busy'), [1, 1])
  assert.deepEqual(lit('busy', 'done'), [0, 1])
  assert.deepEqual(lit('done', 'approval', 'busy', 'approval'), [0, 1, 0, 1])
})

test('走掉的慢慢灭，不是一下没了；太多时先留要人处理的', () => {
  const w = weave(threads('busy', 'busy'))
  w.sync(threads('busy'))
  w.step(1 / 60)
  assert.equal(w.strands.length, 2)
  assert.deepEqual(w.kinds.map((s) => [s.id, s.kind]), [[1, 'busy']])
  run((dt) => w.step(dt), 3)
  assert.equal(w.strands.length, 1)
  const many = weave(threads(...Array<'busy'>(9).fill('busy'), 'approval'))
  assert.equal(many.strands.length, 6)
  assert.ok(many.strands.some((s) => s.tint[0] === 1), '暖的那束不能被挤掉')
})

test('相位走满一圈归零，数字不会一直涨', () => {
  const w = weave(threads('busy'), 0)
  run((dt) => { w.step(dt); assert.ok(strand(w).phase >= 0 && strand(w).phase < LAP) }, 400, 10)
})

test('目录树里的线：从工作台图标底下出发，顺着每一级往下，停在那一行图标的左边', () => {
  const icons = [{ x: 24, y: 20 }, { x: 40, y: 76 }, { x: 56, y: 160 }], path = route(icons, 60)
  assert.equal(path.length, 60)
  assert.deepEqual(path[0], { x: 24, y: 31 })
  near(path.at(-1)!.x, 45, 0.5, '停的地方')
  near(path.at(-1)!.y, 160, 0.5, '停的地方')
  const gaps = path.slice(1).map((p, i) => Math.hypot(p.x - path[i]!.x, p.y - path[i]!.y))
  assert.ok(Math.max(...gaps) - Math.min(...gaps) < 0.6, '每一段一样长')
  assert.ok(path.slice(1).every((p, i) => p.y >= path[i]!.y - 0.01 && p.x >= path[i]!.x - 0.01), '只往下、往右，不回头')
  assert.ok(path.some((p) => Math.abs(p.x - 40) < 0.5 && p.y > 95 && p.y < 145), '第二级要顺着它自己的竖线走')
  assert.equal(route(icons.slice(0, 1).concat({ x: 40, y: 48 }), 8).length, 8, '紧挨着的一行也有路')
  assert.match(smooth(path), /^M24\.0 31\.0Q[\d. ]+(Q[\d. ]+)*L45\.0 160\.0$/)
})

test('光点：从原来的地方亮起，飞到以后灭掉', () => {
  const g: Grain = { from: { x: 0, y: 0 }, to: { x: 100, y: 40 }, bow: { x: 0, y: -30 }, wait: 0.2, size: 1 }
  assert.deepEqual(whereabouts(g, 0), { x: 0, y: 0, light: 0 })
  const waiting = whereabouts(g, 0.15), end = whereabouts(g, 1)
  assert.deepEqual([waiting.x, waiting.y, waiting.light], [0, 0, 1], '没轮到它时亮在原处，看着还是字')
  assert.deepEqual([end.x, end.y, end.light], [100, 40, 0])
  assert.ok(whereabouts(g, 0.6).y < 20, '路上往上绕')
})
