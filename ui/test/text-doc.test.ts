import assert from 'node:assert/strict'
import { test } from 'node:test'
import { TextDoc, toDisk, toEditor, type FileIO, type FileRead } from '../src/text-doc.ts'

test('换行和 BOM 原样写回', () => {
  const cases: [string, string, string][] = [
    ['a\nb\n', 'a\nB\nc\n', 'a\nB\nc\n'],
    ['a\r\nb\r\n', 'a\nx\nb\n', 'a\r\nx\r\nb\r\n'],
    ['a\r\nb', 'a\nb\nc', 'a\r\nb\r\nc'],
    ['\uFEFFa\r\n', 'b\n', '\uFEFFb\r\n'],
    ['\uFEFFa', '', '\uFEFF'],
    // 混着用的：只动改过的那几行
    ['a\r\nb\nc\r\nd\n', 'a\nB\nc\nd\n', 'a\r\nB\nc\r\nd\n'],
    ['a\r\nb\nc\r\n', 'a\nc\n', 'a\r\nc\r\n'],
    ['a\r\nb\nc\r\n', 'a\nb\nnew\nc\n', 'a\r\nb\nnew\r\nc\r\n'],
    ['a\rb\r', 'a\nb\nc\n', 'a\rb\rc\r'],
    ['a\r\nb\r\n', '', ''],
  ]
  for (const [raw, text, want] of cases) {
    assert.equal(toDisk(raw, text), want)
    assert.equal(toDisk(raw, toEditor(raw)), raw)
  }
})

/** 内存里的一个文件 */
class Disk implements FileIO {
  text: string | null
  mtime = 1
  extra: Partial<FileRead> = {}
  saves = 0
  constructor(text: string) { this.text = text }
  write(text: string | null) { this.text = text; this.mtime++ }
  async stamp() { return this.text === null ? null : { mtime: this.mtime, size: this.text.length } }
  async read(path: string): Promise<FileRead> {
    if (this.text === null) throw new Error('没有这个文件')
    return { path, truncated: false, binary: false, text: this.text, mtime: this.mtime, size: this.text.length, ...this.extra }
  }
  async save(_path: string, text: string, expect?: { mtime: number; size: number }) {
    const now = await this.stamp()
    if (expect && (now?.mtime !== expect.mtime || now.size !== expect.size)) return { mtime: 0, size: 0, conflict: true }
    this.write(text)
    this.saves++
    return { mtime: this.mtime, size: text.length }
  }
}
async function open(text: string) {
  const disk = new Disk(text), doc = new TextDoc(disk, await disk.read('/f')), log: string[] = []
  doc.onReload = () => log.push('reload')
  doc.onUneditable = () => log.push('uneditable')
  return { disk, doc, log }
}

test('没改过：跟着磁盘换；保存不写盘', async () => {
  const { disk, doc, log } = await open('a\r\n')
  assert.equal(await doc.save(), true)
  assert.equal(disk.saves, 0)
  disk.write('b\r\n')
  await doc.sync()
  assert.deepEqual([doc.text, doc.dirty, doc.disk, log], ['b\n', false, 'same', ['reload']])
  disk.extra = { truncated: true }
  disk.write('c')
  await doc.sync()
  assert.deepEqual(log, ['reload', 'uneditable'])
})

test('改过又被别处改了：不动用户的内容，保存不覆盖，用户选了才写', async () => {
  const { disk, doc } = await open('a')
  doc.text = 'mine'
  disk.write('theirs')
  assert.equal(await doc.save(), false) // 还没收到变化通知就保存
  assert.deepEqual([doc.text, doc.disk, disk.text], ['mine', 'changed', 'theirs'])
  assert.equal(await doc.save(), false)
  assert.equal(await doc.save(true), true)
  assert.deepEqual([doc.dirty, doc.disk, disk.text], [false, 'same', 'mine'])
  doc.text = 'mine 2'
  disk.write('theirs 2')
  await doc.sync()
  await doc.revert()
  assert.deepEqual([doc.text, doc.dirty, doc.disk], ['theirs 2', false, 'same'])
})

test('内容其实没冲突的不打扰', async () => {
  const { disk, doc } = await open('a')
  doc.text = 'b'
  disk.write('a') // 只是 touch
  assert.equal(await doc.save(), true)
  assert.equal(disk.text, 'b')
  doc.text = 'c'
  disk.write('x')
  await doc.sync()
  assert.equal(doc.disk, 'changed')
  disk.write('b') // 又改回去了
  await doc.sync()
  assert.deepEqual([doc.disk, doc.text, doc.dirty], ['same', 'c', true])
  disk.write('c') // 别处改成了一样的
  await doc.sync()
  assert.deepEqual([doc.disk, doc.dirty], ['same', false])
})

test('被删掉：内容留着，可以重新创建', async () => {
  const { disk, doc } = await open('a')
  disk.write(null)
  await doc.sync()
  assert.deepEqual([doc.text, doc.disk], ['a', 'gone'])
  assert.equal(await doc.save(), false)
  assert.equal(await doc.save(true), true)
  assert.equal(disk.text, 'a')
})

test('保存途中又打了字、又来了变化通知', async () => {
  const { disk, doc, log } = await open('a')
  doc.text = 'b'
  const saved = doc.save(), synced = doc.sync()
  await Promise.resolve()
  await Promise.resolve()
  doc.text = 'bc'
  await Promise.all([saved, synced])
  assert.deepEqual([disk.text, doc.text, doc.dirty, doc.disk, log], ['b', 'bc', true, 'same', []])
})

test('保存失败后还能再存', async () => {
  const { disk, doc } = await open('a')
  const { save } = disk
  disk.save = async () => { throw new Error('没有权限') }
  doc.text = 'b'
  await assert.rejects(doc.save(), /没有权限/)
  assert.equal(doc.dirty, true)
  disk.save = save
  assert.equal(await doc.save(), true)
})
