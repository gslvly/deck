// 配色够不够清楚：对比度，色弱时还分不分得开。底色从样式里读，改了哪边都会查到
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { CATEGORIES, categoryIndex, colorOf, PALETTE } from '../src/highlight/theme.ts'

const read = (name: string) => readFileSync(new URL(`../src/${name}`, import.meta.url), 'utf8')
const css = read('preview.css') + read('style.css'), shared = read('base.css')
const variable = (name: string) => new RegExp(`${name}: (#[0-9a-f]+);`, 'i').exec(shared)?.[1]
const background = (selector: string) => {
  const line = css.split('\n').find((l) => l.startsWith(`${selector} {`)), found = /background: (?:var\((--[a-z]+)\)|(#[0-9a-f]+))/i.exec(line ?? '')
  const color = found?.[1] ? variable(found[1]) : found?.[2]
  assert.ok(color, selector)
  return color
}
type Rgb = number[]
const parse = (hex: string): Rgb => (hex.slice(1).match(/../g) ?? []).map((p) => parseInt(p, 16) / 255)
/** 半透明的叠到底色上 */
const over = (top: string, base: Rgb) => { const [r, g, b, a = 1] = parse(top); return [r!, g!, b!].map((c, i) => c * a + base[i]! * (1 - a)) }
const linear = (rgb: Rgb) => rgb.map((c) => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4))
const luminance = (rgb: Rgb) => { const [r, g, b] = linear(rgb); return 0.2126 * r! + 0.7152 * g! + 0.0722 * b! }
const contrast = (a: Rgb, b: Rgb) => { const [x, y] = [luminance(a), luminance(b)].sort((m, n) => n - m); return (x! + 0.05) / (y! + 0.05) }

const base = parse(background('.screen')), line = over(background('.cm-editor.cm-focused .cm-activeLine'), base)
const QUIET = new Set(['symbol', 'comment', 'strike', 'link'])

test('对底色：标点、注释 4.5 以上，其余 7 以上；叠在选中、查找命中上都有 4.5', (t) => {
  const marks = {
    选中: '.cm-editor.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground', 没焦点的选中: '.cm-editor .cm-selectionLayer .cm-selectionBackground',
    相同的词: '.cm-editor .cm-selectionMatch', 查找命中: '.cm-editor .cm-searchMatch', 当前命中: '.cm-editor .cm-searchMatch-selected',
  }
  for (const name of CATEGORIES) {
    const color = parse(colorOf(name)), on = contrast(color, line), least = QUIET.has(name) ? 4.5 : 7
    assert.ok(on >= least, `${name} 在当前行上只有 ${on.toFixed(2)}`)
    const lows = Object.entries(marks).map(([mark, selector]) => [mark, contrast(color, over(background(selector), line))] as const)
    for (const [mark, value] of lows) assert.ok(value >= 4.5, `${name} 叠在${mark}上只有 ${value.toFixed(2)}`)
    t.diagnostic(`${name} 底色 ${contrast(color, base).toFixed(1)}，${lows.map(([mark, value]) => `${mark} ${value.toFixed(1)}`).join('，')}`)
  }
})

/** 看不出红、看不出绿的人看到的颜色（Machado 2009，最重一档） */
const BLIND = {
  正常: [[1, 0, 0], [0, 1, 0], [0, 0, 1]],
  红色弱: [[0.152286, 1.052583, -0.204868], [0.114503, 0.786281, 0.099216], [-0.003882, -0.048116, 1.051998]],
  绿色弱: [[0.367322, 0.860646, -0.227968], [0.280085, 0.672501, 0.047413], [-0.01182, 0.04294, 0.968881]],
}
/** OKLab 里的距离，乘 100。2 左右刚看得出，8 以上一眼分得开 */
function distance(a: string, b: string, matrix: number[][]) {
  const lab = (hex: string) => {
    const seen = matrix.map((row) => Math.min(1, Math.max(0, linear(parse(hex)).reduce((sum, c, i) => sum + c * row[i]!, 0))))
    const lms = [[0.4122214708, 0.5363325363, 0.0514459929], [0.2119034982, 0.6806995451, 0.1073969566], [0.0883024619, 0.2817188376, 0.6299787005]].map((row) => Math.cbrt(row.reduce((sum, k, i) => sum + k * seen[i]!, 0)))
    return [[0.2104542553, 0.793617785, -0.0040720468], [1.9779984951, -2.428592205, 0.4505937099], [0.0259040371, 0.7827717662, -0.808675766]].map((row) => row.reduce((sum, k, i) => sum + k * lms[i]!, 0))
  }
  const x = lab(a), y = lab(b)
  return Math.hypot(...x.map((v, i) => v - y[i]!)) * 100
}

test('常挨在一起的词分得开，红绿色弱也一样', (t) => {
  const pairs = [
    ['flow', 'string'], ['flow', 'function'], ['string', 'function'], ['keyword', 'string'], ['keyword', 'function'], ['flow', 'text'], ['function', 'text'], ['string', 'comment'], ['string', 'literal'],
    ['flow', 'keyword'], ['type', 'keyword'], ['type', 'function'], ['type', 'text'], ['property', 'string'], ['inserted', 'deleted'], ['comment', 'symbol'],
  ] as const
  const strong = new Set(['flow string', 'flow function', 'string function', 'keyword string', 'keyword function'])
  for (const [a, b] of pairs) {
    const found = Object.entries(BLIND).map(([who, matrix]) => [who, distance(colorOf(a), colorOf(b), matrix)] as const)
    t.diagnostic(`${a} 和 ${b}：${found.map(([who, d]) => `${who} ${d.toFixed(1)}`).join('，')}`)
    for (const [who, d] of found) assert.ok(d >= (strong.has(`${a} ${b}`) ? 8 : 4), `${who}看 ${a} 和 ${b} 只差 ${d.toFixed(1)}`)
  }
})

test('用不了 CSS 变量的地方，颜色和 base.css 一样', () => {
  const terminal = read('terminal.ts')
  assert.equal(/ background: '(#\w+)'/.exec(terminal)?.[1], variable('--screen'))
  assert.equal(/ cursor: '(#\w+)'/.exec(terminal)?.[1], variable('--cool'))
  assert.deepEqual(/bodyColour = application\.NewRGB\((.+)\)/.exec(read('../../desktop_windows.go'))?.[1]?.split(', ').map(Number), parse(variable('--body')!).map((c) => Math.round(c * 255)))
})

test('界面上的字：正文 7 以上，说明和有颜色的 4.5 以上，用不了的 3 以上；亮底上的深字也看得清', (t) => {
  const check = (name: string, on: string, least: number) => {
    const value = contrast(parse(variable(name)!), parse(variable(on)!))
    t.diagnostic(`${name} 在 ${on} 上 ${value.toFixed(1)}`)
    assert.ok(value >= least, `${name} 在 ${on} 上只有 ${value.toFixed(2)}`)
  }
  for (const on of ['--body', '--screen', '--raised']) {
    for (const name of ['--ink', '--bright']) check(name, on, 7)
    for (const name of ['--dim', '--cool', '--aqua', '--violet', '--warm', '--good', '--bad']) check(name, on, 4.5)
  }
  check('--faint', '--body', 3)
  for (const on of ['--cool', '--warm', '--good', '--bad']) check('--on-light', on, 7)
})

test('官方规则里的叫法找不到就退一级', () => {
  assert.equal(categoryIndex('string.special.path'), categoryIndex('string'))
  assert.equal(categoryIndex('function.method.call'), categoryIndex('function'))
  assert.equal(categoryIndex('keyword.control'), categoryIndex('flow'))
  assert.equal(categoryIndex('_name'), undefined)
  assert.ok(PALETTE.every((look) => /^#[0-9A-F]{6}( |$)/.test(look)))
})
