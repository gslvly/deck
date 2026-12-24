import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { CHOICES, drift, FIGURES, figureOf, HERE, HUES, hueOf, lookName, shades, THREADS, trace } from '../src/machine/look.ts'

const LAP = 10 * Math.PI

test('能选的外观各不相同，也不会和本机撞色', () => {
  assert.equal(new Set(CHOICES.map(lookName)).size, CHOICES.length)
  assert.ok(CHOICES.every((c) => hueOf(c) !== hueOf(HERE)))
})

test('同一种颜色的两台，图形不同', () => {
  for (const c of CHOICES.filter((c) => c < 6)) assert.notEqual(figureOf(c), figureOf(c + 6))
})

test('图形不出圈，流满一圈接得上', () => {
  for (const f of FIGURES.keys()) for (let n = 0; n < THREADS[f]!; n++) for (let i = 0; i <= 40; i++) for (const p of [0, 1.7, 9]) {
    const { x, y } = trace(f, n, i / 40, p, 1), again = trace(f, n, i / 40, p + LAP, 1)
    assert.ok(Math.hypot(x, y) < 1.05, `${FIGURES[f]} 出圈了：${Math.hypot(x, y)}`)
    assert.ok(Math.hypot(x - again.x, y - again.y) < 1e-6, `${FIGURES[f]} 接不上`)
  }
})

test('名字底下的光丝不会碰到字，流满一圈接得上', () => {
  for (const f of FIGURES.keys()) for (const n of [0, 1]) for (let x = 0; x < 240; x += 7) {
    assert.ok(Math.abs(drift(f, n, x, 2)) <= 5)
    assert.ok(Math.abs(drift(f, n, x, 2) - drift(f, n, x, 2 + LAP)) < 1e-6)
  }
})

test('同一台上的会话深浅不同', () => {
  for (const c of [HERE, ...CHOICES]) assert.equal(new Set(shades(c).map(String)).size, 3)
})

test('样式表里每种外观都有颜色', () => {
  const css = readFileSync(new URL('../src/machine/machine.css', import.meta.url), 'utf8')
  for (let i = 0; i < HUES.length * 2; i++) assert.ok(css.includes(`[data-look="${i}"]`), `少了 ${i}`)
})
