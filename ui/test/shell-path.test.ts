import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { test } from 'node:test'
import { quote, relative } from '../src/shell-path.ts'

test('相对路径', () => {
  for (const [cwd, path, want] of [
    ['/home/a/p', '/home/a/p/src/x.ts', 'src/x.ts'],
    ['/home/a/p/src', '/home/a/p/README.md', '../README.md'],
    ['/home/a/p', '/home/a/pp/x', '../pp/x'],
    ['/home/a/p', '/home/a/p', '.'],
    ['/home/a/p/src', '/home/a/p', '..'],
    ['/home/a', '/mnt/c/x', '/mnt/c/x'],
    ['/', '/etc/hosts', 'etc/hosts'],
  ] as const) assert.equal(relative(cwd, path), want)
})

test('引号：普通的不加，加了的 shell 能还原', () => {
  for (const p of ['src/x.ts', '../文档/说明-1.md', 'a@2x.png']) assert.equal(quote(p), p)
  for (const p of ['带 空格/a.txt', "it's", '$HOME', 'a;b', '~x', '=ls', '[id].vue', '(组)/页.tsx', "a\nb'\\c", 'x\x1b[201~y', 'x\x9by']) {
    assert.ok(!/[\x00-\x1f\x7f-\x9f]/.test(quote(p)))
    assert.equal(execFileSync('bash', ['-c', `printf %s ${quote(p)}`], { encoding: 'utf8', env: { ...process.env, LC_ALL: 'C.UTF-8' } }), p)
  }
  assert.equal(quote('-rf'), './-rf')
})
