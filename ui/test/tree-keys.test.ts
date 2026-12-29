import assert from 'node:assert/strict'
import { test } from 'node:test'
import type { TreeNode } from '../src/tree.ts'
import { TreeKeys } from '../src/tree-keys.ts'

// 只冒充用得到的那点 DOM
class Input {}
const heard: Record<string, (e: any) => void> = {}
Object.assign(globalThis, { HTMLInputElement: Input, addEventListener: (type: string, fn: (e: any) => void) => { heard[type] = fn } })

/** 点的地方：inside 是在目录树里，within 是在哪种元素里，machine 是在哪台机器的那一组 */
const spot = (inside: boolean, within = '', machine = '') => ({ inside, machine, closest: (sel: string) => (sel === within ? {} : null) })

function setup() {
  const did: string[] = []
  const lit = new Set<string>()
  const undoable = new Set<string>()
  const node = (name: string, machine = '') => ({
    path: name, machine,
    row: { isConnected: true, classList: { add: () => lit.add(name), remove: () => lit.delete(name) } },
  }) as unknown as TreeNode
  const keys = new TreeKeys({ contains: (at: { inside?: boolean }) => !!at.inside } as unknown as HTMLElement, {
    copy: (n) => did.push(`复制 ${n.path}`), paste: (n) => did.push(`粘贴 ${n.path}`), rename: (n) => did.push(`改名 ${n.path}`), undo: (m) => did.push(`撤销${m && ` ${m}`}`),
    owner: (at) => (at as unknown as { machine?: string }).machine ?? '', undoable: (m) => undoable.has(m),
  })
  const click = (n: TreeNode) => { heard.mousedown!({ target: spot(true, '', n.machine) }); keys.select(n) }
  /** 按 Ctrl+某键，返回有没有拦下 */
  const ctrl = (code: string, more: object = {}) => {
    let stopped = false
    heard.keydown!({ key: code.at(-1), code, ctrlKey: true, target: {}, preventDefault() {}, stopImmediatePropagation() { stopped = true }, ...more })
    return stopped
  }
  return { keys, did, lit, node, click, ctrl, undoable }
}

test('点中的行亮着，按键归它', () => {
  const { did, lit, node, click, ctrl } = setup()
  assert.equal(ctrl('KeyC'), false)
  click(node('a'))
  click(node('b'))
  assert.deepEqual([...lit], ['b'])
  assert.ok(ctrl('KeyC') && ctrl('KeyV') && ctrl('KeyZ'))
  assert.ok(ctrl('KeyV', { repeat: true })) // 按住不放只算一次，但也不漏给终端
  assert.deepEqual(did, ['复制 b', '粘贴 b', '撤销'])
})

test('F2 改名：工作台那一行、带着 Ctrl 的不算', () => {
  const { did, node, click, ctrl } = setup()
  const f2 = (more: object = {}) => ctrl('F2', { key: 'F2', ctrlKey: false, ...more })
  const root = node('w'), file = Object.assign(node('a'), { parent: root })
  assert.equal(f2(), false)
  click(root)
  assert.equal(f2(), false)
  click(file)
  assert.ok(f2())
  assert.deepEqual(did, ['改名 a'])
  assert.equal(f2({ ctrlKey: true }), false)
})

test('点别处、按别的键，按键还回去', () => {
  const { keys, did, lit, node, click, ctrl, undoable } = setup()
  const a = node('a')
  const leave: [string, () => void][] = [
    ['点终端', () => heard.mousedown!({ target: spot(false) })],
    ['点行上的按钮', () => heard.mousedown!({ target: spot(true, 'button') })],
    ['打字', () => ctrl('KeyA', { ctrlKey: false })],
    ['Ctrl+Shift+C', () => ctrl('KeyC', { shiftKey: true })],
    ['切工作台', () => keys.release()],
  ]
  undoable.add('')
  for (const [what, go] of leave) {
    click(a)
    go()
    assert.equal(lit.size, 0, what)
    assert.ok(!ctrl('KeyC') && !ctrl('KeyV') && !ctrl('KeyZ'), what)
  }
  assert.deepEqual(did, [])
})

test('右键菜单、单按 Ctrl 不算离开；行没了就不管', () => {
  const { node, click, ctrl } = setup()
  const a = node('a')
  click(a)
  heard.mousedown!({ target: spot(false, '.menu') })
  ctrl('ControlLeft', { key: 'Control' })
  assert.ok(ctrl('KeyC'))
  Object.assign(a.row, { isConnected: false })
  assert.equal(ctrl('KeyC'), false)
})

test('在输入框里打字，按键归输入框', () => {
  const { did, node, click, ctrl } = setup()
  click(node('a'))
  const naming = Object.assign(new Input(), { inside: true })
  assert.ok(!ctrl('KeyC', { target: naming }) && !ctrl('KeyV', { target: naming }))
  assert.deepEqual(did, [])
  assert.ok(ctrl('KeyC')) // 填完名字还亮着
})

test('有好几台机器时，撤销归最后点的那台', () => {
  const { keys, did, node, click, ctrl, undoable } = setup()
  undoable.add('far')
  click(node('a'))
  assert.equal(ctrl('KeyZ'), false) // 本机没有可以撤销的
  click(node('b', 'far'))
  assert.ok(ctrl('KeyZ'))
  keys.arm('') // 刚在本机粘贴过
  assert.ok(ctrl('KeyZ'))
  assert.deepEqual(did, ['撤销 far', '撤销'])
})
