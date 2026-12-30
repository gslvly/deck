// 自测目录树里的拖动：同一台上放进别的文件夹是移动，按着 Ctrl 是复制；两台机器之间直接传过去。
// 真的拖不了，指针事件是冒充的；交给系统、拖到桌面的那一段在 shelldrag_windows_test.go
import type { Bridge } from './bridge'
import { dialog, sleep, text, until } from './selftest'
import type { Session } from './sessions'

const $$ = (sel: string) => [...document.querySelectorAll<HTMLElement>(sel)]
const row = (path: string) => $$('#trees .row').find((r) => r.title === path)
/** 正在收起的不算看得见 */
const visible = (path: string) => { const r = row(path); return !!r?.offsetParent && !r.closest('.kids:not(.out)') }
const trees = () => document.getElementById('trees')!
function check(what: string, ok: boolean) { if (!ok) throw new Error(what) }

/** 跟着鼠标的那行字 */
export const tip = () => document.querySelector<HTMLElement>('.drag-tip:not([hidden])')?.textContent
export const point = (type: string, at: Element, clientX: number, clientY: number, more: PointerEventInit = {}) =>
  at.dispatchEvent(new PointerEvent(type, { clientX, clientY, buttons: 1, bubbles: true, cancelable: true, ...more }))
const middle = (e: Element) => { const r = e.getBoundingClientRect(); return [r.x + 60, r.y + r.height / 2] as const }

/** 冒充的指针抓不住 */
export async function uncaptured(fn: () => Promise<void>) {
  const host = trees(), { setPointerCapture } = host
  host.setPointerCapture = () => {}
  try { await fn() } finally { host.setPointerCapture = setPointerCapture }
}

/** 把一行拖到另一行上放下，返回放下之前显示的字 */
async function dragRow(from: string, to: string, copy = false) {
  let said = ''
  await uncaptured(async () => {
    point('pointerdown', row(from)!, ...middle(row(from)!))
    const [x, y] = middle(row(to)!)
    point('pointermove', trees(), x + 20, y, { ctrlKey: copy }) // 拖到自己身上也要挪一段，不然算手抖
    said = tip() ?? ''
    point('pointerup', trees(), x + 20, y, { buttons: 0 })
  })
  await sleep(0) // 松手以后的那一下点击不算
  return said
}

const press = (key: string, more: KeyboardEventInit = {}) =>
  document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more }))
const undo = () => press('z', { code: 'KeyZ', ctrlKey: true })

/** 同一台上：能移、能复制、能撤销；放不了的地方不亮 */
export async function moveTest(bridge: Bridge, api: string) {
  const file = `${api}/file2.txt`, docs = `${api}/docs`, inside = `${docs}/file2.txt`
  const opened = () => row(docs)!.classList.contains('open')
  let said = await dragRow(file, docs)
  check(`没说会移动：${said}`, said === '移动到 docs')
  await until('移进去', () => visible(inside) && !row(file))
  undo()
  await until('移回来', () => visible(file) && !row(inside))
  said = await dragRow(file, docs, true)
  check(`没说会复制：${said}`, said === '复制到 docs')
  await until('复制进去', () => visible(inside) && visible(file))
  undo()
  await until('撤销复制', () => !row(inside) && visible(file))
  row(docs)!.click()
  check('docs 该收起来了', !opened())

  said = await dragRow(file, `${api}/README.md`)
  check(`已经在这里了，不该能放：${said}`, said === 'file2.txt')
  said = await dragRow(docs, docs)
  check(`不能放进它自己里面：${said}`, said === 'docs')
  await uncaptured(async () => { // 停一会儿展开；Esc 不放
    const at = middle(row(docs)!)
    point('pointerdown', row(file)!, ...middle(row(file)!))
    point('pointermove', trees(), ...at)
    check('没标出文件夹', $$('.dropping > .row').map((r) => r.title).join() === docs && document.body.classList.contains('can-drop'))
    await until('停一会儿自动展开', opened)
    await sleep(400)
    await bridge.call('test:shot', { arg: 'drag' })
    press('Escape')
    check('Esc 没收拾干净', !tip() && !$$('.dropping').length && !document.body.matches('.dragging, .can-drop'))
    point('pointerup', trees(), ...at, { buttons: 0 })
  })
  await sleep(300)
  check('取消了还移', !!row(file) && !row(inside))
  row(docs)!.click()
}

/** 出了窗口以后：松了手页面马上收拾干净；上一次的消息不影响这一次；macOS 上回到窗口里，鼠标在哪由外壳说 */
export async function outsideTest(bridge: Bridge, api: string) {
  const file = `${api}/file2.txt`, docs = `${api}/docs`, inside = `${docs}/file2.txt`
  const [x, y] = middle(row(docs)!), clean = () => !tip() && !$$('.dropping').length && !document.body.matches('.dragging, .can-drop')
  const say = async (state: string, more: object = {}) => { bridge.send('test:drag', { data: { state, ...more } }); await sleep(120) }
  const lift = async () => { point('pointerdown', row(file)!, ...middle(row(file)!)); point('pointermove', trees(), x, y); await sleep(60) }
  await uncaptured(async () => {
    await lift()
    await say('out')
    check('出了窗口还显示着', !tip() && !$$('.dropping').length)
    await say('end')
    await until('在外面松了手，收拾干净', clean, 1000) // 一起跑的窗口多时，消息会到得慢些

    await lift()
    await say('end', { turn: -1 })
    check(`上一次的消息打断了这一次：${tip()}`, tip() === '移动到 docs')
    await say('out')
    await say('over', { x, y, copy: true })
    check(`回来了，没说会复制：${tip()}`, tip() === '复制到 docs')
    await say('over', { x, y })
    check(`回来了，没说会移动：${tip()}`, tip() === '移动到 docs' && document.body.classList.contains('can-drop'))
    point('pointerup', trees(), x, y, { buttons: 0 })
    check('还在系统手里，页面自己不该放下', !!tip())
    await say('drop', { x, y })
    check('放下了，没收拾干净', clean())
  })
  await until('移进去', () => visible(inside) && !row(file))
  undo()
  await until('移回来', () => visible(file) && !row(inside))
  point('pointerdown', row(docs)!, x, y) // 拖完以后，重新按下的才算点击
  point('pointerup', row(docs)!, x, y, { buttons: 0 })
  row(docs)!.click()
  check('docs 该收起来了', !row(docs)!.classList.contains('open'))
}

/** 两台之间：权限和 Windows 上不能用的名字都不变；大的看得到传了多少，能停。用到的文件由 scripts/verify.sh 收拾 */
export async function carryTest(bridge: Bridge, mine: Session, theirs: Session, here: string, far: string) {
  const run = (s: Session, line: string) => s.view.term.input(`clear; ${line}\r`)
  const greeted = (s: Session) => /^你好$/m.test(text(s))
  run(mine, `mkdir ${here}/传; echo 'echo 你好' > ${here}/传/a:b.sh; chmod +x ${here}/传/a:b.sh; truncate -s 20G ${here}/大的`)
  await until('本机的文件', () => visible(`${here}/传`) && visible(`${here}/大的`))
  let said = await dragRow(`${here}/传`, far)
  check(`没说复制到哪台：${said}`, said === '复制到 测试机 的 项目')
  await until('传到服务器', () => visible(`${far}/传`))
  check('本机的不该动', visible(`${here}/传`))
  run(theirs, `${far}/传/a:b.sh`)
  await until('在服务器上能运行', () => greeted(theirs))

  run(theirs, `mkdir ${far}/回; cp ${far}/传/a:b.sh ${far}/回/`)
  await until('服务器上的文件', () => visible(`${far}/回`))
  said = await dragRow(`${far}/回`, here)
  check(`没说复制到本机：${said}`, said.startsWith('复制到 ') && said.endsWith(' 的 deck-web-places'))
  await until('传回本机', () => visible(`${here}/回`))
  run(mine, `${here}/回/a:b.sh`)
  await until('在本机能运行', () => greeted(mine))

  await dragRow(`${here}/大的`, far)
  await until('看得到传了多少', () => /到 测试机 · \d+%，共 20 GB/.test($$('.job')[0]?.innerText ?? ''))
  await sleep(450) // 等它淡入
  await bridge.call('test:shot', { arg: 'job' })
  document.querySelector<HTMLElement>('.job button')!.click()
  await until('停了', () => !$$('.job').length)
  await sleep(300)
  check(`停了还放过去，或者报了错：${dialog.title}`, !row(`${far}/大的`) && !dialog.title)
}
