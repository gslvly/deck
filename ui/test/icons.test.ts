// 文件用什么图标；图标的路径写得对不对
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { FOLDER, lookOf } from '../src/file-icons.ts'
import { ICONS } from '../src/icons.ts'

test('先看整个名字，再看后缀，都不认识的是一张纸', () => {
  const look = (name: string) => lookOf(name)[0]
  assert.equal(look('main.go'), 'GO')
  assert.equal(look('App.TSX'), 'TS')
  assert.equal(look('types.d.ts'), 'TS')
  assert.equal(look('package.json'), 'braces')
  assert.equal(look('package-lock.json'), 'lock')
  assert.equal(look('Dockerfile'), 'box')
  assert.equal(look('.gitignore'), 'branch')
  assert.equal(look('go.mod'), 'box')
  assert.equal(look('说明.md'), 'heading')
  for (const name of ['README', 'a.unknown', 'x.', '.vimrc']) assert.equal(look(name), 'page', name)
})

test('没有后缀的，名字碰巧像后缀也不算', () => {
  for (const name of ['go', 'lock', 'env', 'c']) assert.equal(lookOf(name)[0], 'page', name)
})

test('图标都是 16×16 里的线条', () => {
  for (const [name, d] of Object.entries(ICONS)) {
    assert.match(d, /^M[\d\s.,MmLlHhVvCcSsQqAaZz-]+$/, name)
    const start = /^M([\d.]+)[ ,]([\d.]+)/.exec(d)!
    assert.ok([start[1], start[2]].every((v) => Number(v) >= 0 && Number(v) <= 16), name)
  }
})

test('文件夹的两种样子，Windows 用的 CSS 和 macOS 用的属性一样', () => {
  const css = readFileSync(new URL('../src/sidebar.css', import.meta.url), 'utf8')
  assert.deepEqual([...css.matchAll(/\.front \{ d: path\("([^"]+)"\)/g)].map((m) => m[1]), [FOLDER.shut, FOLDER.open])
})
