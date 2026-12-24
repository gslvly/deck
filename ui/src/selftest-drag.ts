// 自测拖放：资源管理器 → 目录树是复制进去，目录树 → 终端是填相对路径。在目录树里拖的见 selftest-carry.ts。真的拖不了，事件是冒充的，拖进来的路径由外壳直接给
import type { Bridge } from './bridge'
import { moveTest, outsideTest, tip } from './selftest-carry'
import { sleep, text, until } from './selftest'
import type { Session } from './sessions'

const $$ = (sel: string) => [...document.querySelectorAll<HTMLElement>(sel)]
const row = (path: string) => $$('.row').find((r) => r.title === path)
/** 正在收起的不算看得见 */
const visible = (path: string) => { const r = row(path); return !!r?.offsetParent && !r.closest('.kids:not(.out)') }
const opened = (path: string) => row(path)!.classList.contains('open')
function check(what: string, ok: boolean) { if (!ok) throw new Error(what) }

export async function dragTest(bridge: Bridge, s: Session, api: string) {
  await dropFiles(bridge, api)
  await dragPath(s, api)
  await moveTest(bridge, api)
  await outsideTest(bridge, api)
}

async function dropFiles(bridge: Bridge, api: string) {
  const docs = `${api}/docs`, trees = document.getElementById('trees')!, sidebar = document.getElementById('sidebar')!
  const dataTransfer = new DataTransfer()
  dataTransfer.items.add(new File(['x'], 'x'))
  const fire = (type: string, at: Element) => at.dispatchEvent(new DragEvent(type, { bubbles: true, cancelable: true, dataTransfer }))
  const aimed = () => $$('.dropping > .row').map((r) => r.title).join()
  const block = (e: Event) => e.stopPropagation() // 假文件没有路径，别让 Wails 拿去问
  sidebar.addEventListener('drop', block)
  try {
    check('docs 应该收着', !opened(docs))
    fire('dragover', row(`${api}/README.md`)!)
    check(`指着文件，应该放到它旁边：${aimed()}`, aimed() === api)
    fire('dragover', trees)
    check(`指着空白处，应该放进当前工作台：${aimed()}`, aimed() === api && trees.hasAttribute('data-file-drop-target'))
    fire('dragover', row(docs)!)
    check(`没标出文件夹：${aimed()}`, aimed() === docs)
    await until('停一会儿自动展开', () => opened(docs))
    fire('dragleave', row(docs)!)
    check('拖走了还标着', !aimed())

    fire('dragover', row(docs)!)
    fire('drop', row(docs)!)
    check('放下了还标着', !aimed())
    bridge.send('test:drop', { data: [`${api}/README.md`, `${api}/带 空格`] })
    await until('拖进来的复制好', () => visible(`${docs}/README.md`) && visible(`${docs}/带 空格`))
    await sleep(100)
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', code: 'KeyZ', ctrlKey: true, bubbles: true, cancelable: true }))
    await until('一次撤掉', () => !row(`${docs}/README.md`) && !row(`${docs}/带 空格`))
    row(docs)!.click()
    check('没收起', !opened(docs))
  } finally {
    sidebar.removeEventListener('drop', block)
  }
}

async function dragPath(s: Session, api: string) {
  const trees = document.getElementById('trees')!, terms = document.getElementById('terms')!
  const space = row(`${api}/带 空格`)!, inside = terms.getBoundingClientRect(), from = space.getBoundingClientRect()
  const fire = (type: string, at: Element, clientX: number, clientY: number, buttons = 1) =>
    at.dispatchEvent(new PointerEvent(type, { clientX, clientY, buttons, bubbles: true, cancelable: true }))
  const x = from.x + 40, y = from.y + 10, tx = inside.x + 200, ty = inside.y + 200
  const capture = trees.setPointerCapture
  trees.setPointerCapture = () => {} // 冒充的指针抓不住
  try {
    fire('pointerdown', space, x, y)
    fire('pointermove', space, x + 2, y)
    check('手抖一下不算拖', !tip())
    fire('pointermove', trees, x + 30, y)
    check(`没显示拖的是什么：${tip()}`, tip() === '带 空格' && !terms.classList.contains('dropping'))
    fire('pointermove', trees, tx, ty)
    check(`没标出终端，或没显示要填什么：${tip()}`, terms.classList.contains('dropping') && tip() === "'带 空格'")
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    check('Esc 没取消', !tip() && !terms.classList.contains('dropping'))
    fire('pointerup', trees, tx, ty, 0)
    space.click()
    check('拖完松手不该算点击', !opened(space.title))
    await sleep(300)
    check('取消了还填', !text(s).includes("'带 空格'"))

    fire('pointerdown', space, x, y)
    fire('pointermove', trees, tx, ty)
    fire('pointerup', trees, tx, ty, 0)
    await until('路径填进终端', () => text(s).includes("'带 空格'"))
    check('没收拾干净，或焦点不在终端', !tip() && !terms.classList.contains('dropping') && !!document.activeElement?.closest('#terms') && !$$('.row.selected').length)
    s.view.term.input('\x15')
    await sleep(100)
    space.click()
    check('之后点击不灵了', opened(space.title))
    space.click()
  } finally {
    trees.setPointerCapture = capture
  }
}
