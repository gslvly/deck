// test/samples 里的每个小样例都和 test/snapshots 里存的染色比。改了规则：npm run snapshots 重存，再逐行看 diff 对不对
import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { test } from 'node:test'
import { ChangeSet } from '@codemirror/state'
import { languageOf } from '../src/syntax.ts'
import { colorsOf, openDocument } from '../tools/packs-node.mts'
import { SAMPLES as folder, snapshot, SNAPSHOTS } from '../tools/snapshot.mts'


for (const name of readdirSync(folder)) {
  test(`${name} 的染色和快照一样`, async () => {
    const saved = new URL(`${name}.txt`, SNAPSHOTS), update = `npm run snapshots ${name}`
    assert.ok(existsSync(saved), `还没有快照，用 ${update} 存一份，看过再提交`)
    assert.equal(await snapshot(name, readFileSync(new URL(name, folder), 'utf8')), readFileSync(saved, 'utf8'), `染色变了。是有意改的就用 ${update} 重存，再看 diff`)
  })

  test(`${name} 截断、乱改都不崩`, async () => {
    const original = readFileSync(new URL(name, folder), 'utf8'), language = languageOf(name)
    for (let part = 1; part < 8; part++) {
      let text = original.slice(0, Math.floor(original.length * part / 8))
      const document = openDocument(language, text)
      assert.ok(await colorsOf(document, [{ from: 0, to: text.length }]))
      // 每隔一截挖掉一点，换成容易惹事的字
      for (let at = 5; at + 9 < text.length; at += 97) {
        const insert = ['"', '{', '<', '`', '*/', '\n'][at % 6]!, set = ChangeSet.of({ from: at, to: at + at % 9, insert }, text.length)
        document.change(set)
        text = text.slice(0, at) + insert + text.slice(at + at % 9)
        assert.ok(document.colors([{ from: 0, to: text.length }]))
      }
      document.destroy()
    }
  })
}

test('没有多余的快照', () => {
  assert.deepEqual(readdirSync(SNAPSHOTS), readdirSync(folder).map((name) => `${name}.txt`))
})
