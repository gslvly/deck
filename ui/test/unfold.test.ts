// 入口面板展开收起：先露出够大的一块，收完了再缩；半路改主意从现在的样子接着走
import assert from 'node:assert/strict'
import { mock, test } from 'node:test'
import { type Size, Unfold, UNFOLD_MS } from '../src/unfold.ts'

/** 假的面板和卡片：大小直接给，动画走到几成也直接给 */
function setup() {
  let progress = 0
  const runs: Record<string, string>[][] = [], shown: [number, number, boolean][] = []
  const animate = (frames: Record<string, string>[]) => { runs.push(frames); return { currentTime: 0, effect: { getComputedTiming: () => ({ progress }) }, cancel() {} } }
  const size: Size = { w: 98, h: 42 }
  const panel = { getBoundingClientRect: () => ({ width: size.w, height: size.h }), get offsetHeight() { return size.h }, classList: { add() {}, remove() {} }, animate }
  const card = { offsetTop: 0, offsetHeight: 100, animate }
  const cards: object[] = []
  const unfold = new Unfold(panel as unknown as HTMLElement, () => cards as HTMLElement[], (s, moving) => shown.push([s.w, s.h, moving]))
  const fit = (w: number, h: number) => { Object.assign(size, { w, h }); unfold.fit() }
  return { fit, runs, shown, card, cards, at: (p: number) => { progress = p } }
}

test('刚出现不用展开；展开前先放大，收完了再缩小', (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { fit, runs, shown } = setup()
  fit(98, 42)
  assert.deepEqual(shown, [[98, 42, false]])
  assert.equal(runs.length, 0)
  fit(360, 150)
  assert.deepEqual(shown.at(-1), [360, 150, true])
  t.mock.timers.tick(UNFOLD_MS)
  assert.deepEqual(shown.at(-1), [360, 150, false])
  fit(98, 42)
  assert.deepEqual(shown.at(-1), [360, 150, true])
  t.mock.timers.tick(UNFOLD_MS)
  assert.deepEqual(shown.at(-1), [98, 42, false])
})

test('半路收起，从现在的大小往回走；大小没变就接着走', (t) => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { fit, runs, at } = setup()
  fit(100, 40)
  fit(300, 140)
  at(0.5)
  fit(300, 140)
  assert.deepEqual(runs.at(-1), [{ width: '100px', height: '40px' }, { width: '300px', height: '140px' }])
  fit(100, 40)
  assert.deepEqual(runs.at(-1), [{ width: '200px', height: '90px' }, { width: '100px', height: '40px' }])
})

test('藏起来不等动画', () => {
  const { fit, shown, runs } = setup()
  fit(98, 42)
  fit(98, 0)
  assert.deepEqual(shown.at(-1), [0, 0, false])
  assert.equal(runs.length, 0)
})

test('列表展开时，上面的卡片从原来的地方挪上去', () => {
  mock.timers.enable({ apis: ['setTimeout'] })
  const { fit, runs, card, cards } = setup()
  cards.push(card)
  fit(360, 142)
  fit(360, 242)
  assert.deepEqual(runs.at(-1), [{ translate: '0 100px' }, { translate: '0 0' }])
  mock.timers.reset()
})
