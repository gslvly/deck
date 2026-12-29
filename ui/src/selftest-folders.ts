// 自测侧栏：上次的工作台还在，目录树跟着磁盘变，添加、切换、移除，断线重连后照常。目录由 scripts/verify.sh 备好
import { getTransport, setTransport } from '@wailsio/runtime'
import type { Bridge } from './bridge'
import { dragTest } from './selftest-drag'
import { dialog, sleep, text, until } from './selftest'
import { renameTest } from './selftest-rename'
import { vineTest } from './selftest-light'
import type { Sessions } from './sessions'

const ROOT = '/tmp/deck-web-folders'
const API = `${ROOT}/api`, OLD = `${ROOT}/old/web`, NEW = `${ROOT}/new/web`

const $$ = <T extends HTMLElement>(sel: string) => [...document.querySelectorAll<T>(sel)]
export const row = (path: string) => $$('.row').find((r) => r.title === path)
/** 正在收起的不算看得见 */
export const visible = (path: string) => { const r = row(path); return !!r?.offsetParent && !r.closest('.kids:not(.out)') }
const button = (path: string, name: string) => [...row(path)!.querySelectorAll('button')].find((b) => b.ariaLabel === name)!
const names = () => $$('#tabs .name').map((n) => n.textContent).join(',')
const current = () => $$('.row.current').map((r) => r.title).join(',')
export function check(what: string, ok: boolean) { if (!ok) throw new Error(what) }

export async function foldersTest(bridge: Bridge, sessions: Sessions, out: Record<string, unknown>) {
  const ready = async (n: number) => {
    await until(`${n} 个终端`, () => sessions.list.length === n)
    const s = sessions.active!
    await until('提示符', () => text(s).trim() !== '')
    return s
  }
  // 启动后就是上次的样子
  let s = await ready(1)
  check(`没恢复上次的工作台：${current()}`, current() === API && !!row(OLD) && s.cwd === API)
  await until('根目录列出来', () => visible(`${API}/README.md`))
  out.order = $$('.workspace .row').filter((r) => r.offsetParent && r.title.startsWith(`${API}/`)).map((r) => r.title.slice(API.length + 1))
  check('顺序不对', String(out.order) === '.git,docs,src,带 空格,.env,file2.txt,file10.txt,go.mod,README.md')
  const ignored = () => $$('.row.ignored').map((r) => r.title.slice(API.length + 1)).join()
  check(`被忽略的不对：${ignored()}`, ignored() === 'file10.txt')
  const down = new MouseEvent('mousedown', { bubbles: true, cancelable: true })
  $$('#body')[0]!.dispatchEvent(down)
  check('按在机身上会抢走终端的焦点', down.defaultPrevented)

  // 磁盘变化。命令在终端里跑，和用户、AI 改文件一样
  const run = (cmd: string) => s.view.term.input(` ${cmd}\r`)
  await sleep(1000)
  row(`${API}/src`)!.click()
  await until('src 展开', () => visible(`${API}/src/deep`))
  const t = performance.now()
  run(`touch ${API}/src/新文件.ts`)
  await until('新文件出现', () => visible(`${API}/src/新文件.ts`))
  out.newFileMs = Math.round(performance.now() - t)
  run(`mv ${API}/src/新文件.ts ${API}/src/deep/x.ts; rm ${API}/go.mod`)
  await until('移走和删除的消失', () => !row(`${API}/src/新文件.ts`) && !row(`${API}/go.mod`))
  row(`${API}/src/deep`)!.click()
  await until('deep 展开', () => visible(`${API}/src/deep/x.ts`))
  run(`rm -r ${API}/src; mkdir -p ${API}/src; touch ${API}/src/again`)
  await until('删掉重建后', () => !row(`${API}/src/deep`) && !!row(`${API}/src`))
  await sleep(500)
  if (!visible(`${API}/src/again`)) row(`${API}/src`)!.click()
  await until('重建的目录能展开', () => visible(`${API}/src/again`))
  run(`touch ${API}/src/later`)
  await until('重建的目录继续更新', () => visible(`${API}/src/later`))
  run(`echo later > ${API}/.gitignore`)
  await until('改了规则，展开着的子目录跟着变暗', () => ignored() === 'src/later,file10.txt')
  const shade = (path: string) => getComputedStyle(row(path)!).color
  check('隐藏的和被忽略的一样暗', new Set([shade(`${API}/.env`), shade(`${API}/file10.txt`), shade(`${API}/README.md`)]).size === 3)
  run(`rm ${API}/.gitignore`)
  await until('去掉规则就恢复', () => ignored() === 'file10.txt')
  row(`${API}/src`)!.click()
  check('没收起', !visible(`${API}/src/later`))
  run(`touch ${API}/src/hidden`)
  await sleep(500)
  row(`${API}/src`)!.click()
  await until('收起时的变化，展开后看得到', () => visible(`${API}/src/hidden`))

  await vineTest(row(`${API}/src/again`)!)

  await menuTest(bridge, run)
  await createTest(run)
  await renameTest(bridge, API, run)
  await dragTest(bridge, s, API)

  // 在指定目录开终端；+ 跟着当前终端所在的目录
  button(`${API}/带 空格`, '在这里开终端').click()
  s = await ready(2)
  run('pwd > here')
  await until('在这个目录里', () => s.cwd === `${API}/带 空格` && names() === 'api,带 空格')
  run(`cd ${API}/docs`)
  await until('认出 cd', () => s.cwd === `${API}/docs`)
  document.querySelector<HTMLElement>('#tabs .new')!.click()
  s = await ready(3)
  check(`+ 开的目录不对：${s.cwd}`, s.cwd === `${API}/docs`)

  // 添加：输错有提示，补全后回车
  const input = document.querySelector<HTMLInputElement>('.add input')!
  const type = (v: string) => { input.value = v; input.dispatchEvent(new Event('input')) }
  const key = (k: string) => input.dispatchEvent(new KeyboardEvent('keydown', { key: k }))
  document.querySelector<HTMLElement>('.add .toggle')!.click()
  type(`${ROOT}/nope`)
  key('Enter')
  await until('提示没有这个文件夹', () => /没有这个文件夹/.test(document.querySelector('.add .error')!.textContent!))
  type(`${ROOT}/new/w`)
  await until('补全', () => $$('.matches button').map((b) => b.textContent).join() === NEW)
  key('Tab')
  check(`Tab 没补全：${input.value}`, input.value === `${NEW}/`)
  key('Enter')
  s = await ready(4)
  check(`添加后没切过去：${current()} ${names()}`, current() === NEW && names() === 'web' && s.cwd === NEW && !input.offsetParent)
  await until('新工作台展开', () => visible(`${NEW}/sub`))
  check('重名的没区分', $$('.row .hint').map((h) => h.textContent).join() === 'old,,new')

  // 切换：标签跟着换，回来还是原来那个；没有终端的自动开一个
  row(API)!.click()
  check(`切回去不对：${names()}`, current() === API && names() === 'api,docs,docs' && sessions.active!.cwd === `${API}/docs`)
  row(OLD)!.click()
  row(API)!.click()
  row(OLD)!.click() // 来回切也只开一个
  s = await ready(5)
  await sleep(500)
  check('重复开了终端', sessions.list.length === 5 && s.cwd === OLD)

  // 移除：终端跟着结束，换到旁边的
  const { sid } = s
  button(OLD, '移除工作台，不删文件').click()
  await until('移除', () => !row(OLD) && current() === API && sessions.list.length === 4)
  await sleep(500)
  const [info] = await bridge.call<{ alive: boolean }[]>('info', { sids: [sid] })
  check('移除后终端还在跑', !info?.alive)

  // 右键「新开为工作台」，再移除
  pick(`${API}/docs`, '新开为工作台')
  s = await ready(5)
  check(`没成为工作台：${current()}`, current() === `${API}/docs` && s.cwd === `${API}/docs`)
  $$('.workspace > .row').find((r) => r.title === `${API}/docs`)!.querySelectorAll('button')[1]!.click()
  await until('又移除', () => !$$('.workspace > .row').some((r) => r.title === `${API}/docs`) && sessions.list.length === 4)
  row(API)!.click()

  // 关掉一个工作台的最后一个终端：不跳到别的工作台
  row(NEW)!.click()
  sessions.close(sessions.active!)
  const empty = document.getElementById('empty')!
  await until('空的提示', () => !empty.hidden && current() === NEW)
  empty.querySelector('button')!.click()
  await ready(4)
  row(API)!.click()

  await keysTest()
  await until('光点收干净', () => !document.querySelector('.dust'), 3000)
  const nameless = $$('button').filter((b) => !(b.ariaLabel || b.textContent!.trim()))
  check(`只有图标的按钮没说是干什么的：${nameless.map((b) => b.outerHTML.slice(0, 80)).join()}`, !nameless.length)

  // 断线重连：标签各回各的工作台，目录树继续更新
  const { pid } = await bridge.call<{ pid: number }>('hello')
  const offline = document.getElementById('offline')!
  s = sessions.active!
  run(`kill -9 ${pid}`)
  await until('断开提示', () => !offline.hidden)
  offline.querySelector('button')!.click()
  await until('重新连上', () => offline.hidden && sessions.list.length === 4 && !sessions.list.includes(s) && !!sessions.active)
  s = sessions.active!
  check(`重连后不对：${current()} ${names()}`, current() === API && names() === 'api,docs,docs')
  await until('重连后的提示符', () => text(s).trim() !== '')
  await sleep(1000)
  run(`touch ${API}/src/重连后`)
  await until('重连后继续更新', () => visible(`${API}/src/重连后`))
  row(`${API}/README.md`)!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true })) // 亮着给截图看
  pick(`${API}/src/again`, '重命名') // 开着给截图看
  naming()!.value = 'later'
  press('Enter')
  await until('提示重名', () => /已经有/.test(document.querySelector('.naming .error')!.textContent!))
  rightClick(`${API}/docs`)
  // 留一个别的工作台里待审批的，给截图看
  sessions.list.find((x) => x.ws === NEW)!.view.term.input(` echo '{"hook_event_name":"PermissionRequest","tool_name":"Bash","tool_input":{"command":"npm test"}}' | ~/deck/bin/deck hook\r`)
  await until('工作台上的状态点', () => !!row(NEW)!.querySelector('.dot.approval'))
}

const menu = () => $$('.menu button').map((b) => b.textContent).join()
function rightClick(path: string) {
  row(path)!.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 120, clientY: 160 }))
}
export function pick(path: string, name: string) {
  rightClick(path)
  $$('.menu button').find((b) => b.textContent === name)!.click()
}

export const naming = () => document.querySelector<HTMLInputElement>('.naming input')
export const press = (key: string, more: KeyboardEventInit = {}) => naming()!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more }))
const clickAway = () => document.getElementById('terms')!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))

/** 新建：回车或点别处就建，Esc 取消，重名有提示，能撤销 */
async function createTest(run: (cmd: string) => void) {
  const inTerminal = () => !!document.activeElement?.closest('#terms')
  const error = () => document.querySelector('.naming .error')?.textContent ?? ''
  const undo = (at: Element) => at.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', code: 'KeyZ', ctrlKey: true, bubbles: true, cancelable: true }))
  check('docs 应该收着', !row(`${API}/docs`)!.classList.contains('open'))

  // 文件夹：收着的会展开；磁盘有变化时，正在填的还在
  pick(`${API}/docs`, '新建文件夹')
  const input = naming()!
  check('没展开，或没能直接打字', row(`${API}/docs`)!.classList.contains('open') && document.activeElement === input)
  input.value = ' 新 目录 '
  run(`touch ${API}/docs/别的`)
  await until('别的文件出现', () => visible(`${API}/docs/别的`))
  check('磁盘一变，输入框就没了', naming() === input && document.activeElement === input && input.value === ' 新 目录 ')
  check('输入框里的 Ctrl+Z 被抢走了', undo(input))
  press('Enter', { isComposing: true })
  await sleep(200)
  check('输入法选字的回车不该提交', naming() === input && !row(`${API}/docs/新 目录`))
  press('Enter')
  await until('文件夹建好', () => !naming() && visible(`${API}/docs/新 目录`))
  check('焦点没回终端', inTerminal())

  // 文件：重名有提示，改了再建；建好就打开，直接能打字
  pick(`${API}/docs`, '新建文件')
  naming()!.value = '别的'
  press('Enter')
  await until('提示重名', () => /已经有「别的」/.test(error()))
  naming()!.value = 'a/b'
  naming()!.dispatchEvent(new Event('input'))
  check('改了名字，提示还在', !error())
  press('Enter')
  await until('提示不能有 /', () => /不能有 \//.test(error()))
  naming()!.value = 'note.md'
  press('Enter')
  await until('文件建好并打开', () => !naming() && visible(`${API}/docs/note.md`) && !!document.activeElement?.closest('.preview'))
  check('撤销没拦下', !undo(document.activeElement!))
  await until('撤销新建', () => !row(`${API}/docs/note.md`))
  document.querySelector<HTMLElement>('.preview .close')!.click()
  await until('预览关掉', () => !document.querySelector<HTMLElement>('.preview')!.offsetParent)

  // Esc 和留空都不建；点别处就建，但不打开
  pick(`${API}/docs`, '新建文件')
  naming()!.value = '不要'
  press('Escape')
  check('Esc 没取消，或焦点没回终端', !naming() && inTerminal())
  pick(`${API}/docs`, '新建文件')
  clickAway()
  check('留空点别处没收起', !naming())
  pick(`${API}/docs`, '新建文件')
  naming()!.value = '点走'
  clickAway()
  await until('点别处也建', () => !naming() && visible(`${API}/docs/点走`))
  check('点走的不该打开，取消的不该建', !document.querySelector<HTMLElement>('.preview')!.offsetParent && !row(`${API}/docs/不要`))
  // 点别处时重名：先提示，再点就收起
  pick(`${API}/docs`, '新建文件')
  naming()!.value = '点走'
  clickAway()
  await until('点别处时重名也提示', () => /已经有/.test(error()))
  clickAway()
  check('再点没收起', !naming())
  run(`rm -r ${API}/docs/{别的,点走,新*}`)
  await until('收拾干净', () => !row(`${API}/docs/点走`) && !row(`${API}/docs/新 目录`))
  row(`${API}/docs`)!.click()
}

/** 点中的行亮着时，Ctrl+C / Ctrl+V / Ctrl+Z 归目录树；不亮就归终端 */
async function keysTest() {
  const click = (at: Element) => {
    at.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
    if (at.isConnected) (at as HTMLElement).click()
  }
  const selected = () => $$('.row.selected').map((r) => r.title).join()
  /** 返回按键有没有传到终端那边；传到了也拦下，不真的发 */
  const ctrl = (key: string) => {
    let passed = false
    const block = (e: Event) => { passed = true; e.stopImmediatePropagation(); e.preventDefault() }
    document.addEventListener('keydown', block, true)
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key, code: `Key${key.toUpperCase()}`, ctrlKey: true, bubbles: true, cancelable: true }))
    document.removeEventListener('keydown', block, true)
    return passed
  }
  const README = `${API}/README.md`, DOCS = `${API}/docs`, SPACE = `${API}/带 空格`
  // 选中文件：粘贴到它旁边。紧接着按，不等复制完
  click(row(README)!)
  check(`点了没亮：${selected()}`, selected() === README)
  check('Ctrl+C / Ctrl+V 传给了终端', !ctrl('c') && !ctrl('v'))
  await until('文件粘贴到旁边', () => visible(`${API}/README - 副本.md`))
  check('Ctrl+Z 传给了终端', !ctrl('z'))
  await until('撤销粘贴文件', () => !row(`${API}/README - 副本.md`))
  // 选中文件夹：放进里面；复制的就是它自己，放到旁边
  click(row(DOCS)!)
  check('文件夹上的 Ctrl+V 传给了终端', selected() === DOCS && !ctrl('v'))
  await until('粘贴到文件夹里', () => visible(`${DOCS}/README.md`))
  ctrl('z')
  await until('撤销粘贴到文件夹', () => !row(`${DOCS}/README.md`))
  click(row(SPACE)!)
  ctrl('c'); ctrl('v')
  await until('文件夹复制到自己旁边', () => visible(`${SPACE} - 副本`))
  ctrl('z')
  await until('撤销粘贴文件夹', () => !row(`${SPACE} - 副本`))
  // 行上的按钮、点别处、按别的键、切工作台：都还给终端
  row(DOCS)!.querySelector('button')!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
  check('点行上的按钮不该选中', !selected() && ctrl('v'))
  click(row(DOCS)!)
  clickAway()
  check('点了终端还亮着，或按键没还给它', !selected() && ctrl('c') && ctrl('v'))
  click(row(SPACE)!)
  check('别的键没传给终端，或按完还亮着', ctrl('l') && !selected() && ctrl('c'))
  click(row(NEW)!)
  check('切了工作台，按键没归终端', current() === NEW && !selected() && ctrl('c'))
  click(row(API)!)
  document.querySelector<HTMLElement>('.preview .close')!.click()
  await sleep(300)
  check(`不该报错：${dialog.detail}`, !dialog.title)
}

/** 右键：复制、粘贴、复制路径、在资源管理器中打开、删除和撤销。「新开为工作台」放在后面单独测。剪贴板是假的，不动用户的 */
async function menuTest(bridge: Bridge, run: (cmd: string) => void) {
  const transport = getTransport()
  let copied = ''
  /** 等报错的小窗出来，再关掉 */
  const told = async (what: string, re: RegExp) => { await until(what, () => re.test(dialog.detail)); dialog.press('知道了') }
  setTransport({ call: async (_o, _m, _w, args) => { copied = args.text } })
  try {
    rightClick(API)
    check(`工作台的菜单：${menu()}`, menu() === '新建文件,新建文件夹,复制,复制路径,粘贴,在资源管理器中打开')
    rightClick(`${API}/README.md`)
    check(`文件的菜单：${menu()}`, menu() === '复制,复制路径,在资源管理器中打开,重命名,删除')
    rightClick(`${API}/docs`)
    check(`文件夹的菜单：${menu()}`, menu() === '新建文件,新建文件夹,复制,复制路径,粘贴,新开为工作台,在资源管理器中打开,重命名,删除')
    check('没标出点的是哪行', $$('.row.target').map((r) => r.title).join() === `${API}/docs`)
    // Esc 只收菜单，不能传给终端里的程序
    let leaked = false
    const spy = (e: KeyboardEvent) => { leaked ||= e.key === 'Escape' }
    document.addEventListener('keydown', spy, true)
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }))
    document.removeEventListener('keydown', spy, true)
    check('Esc 没收起菜单，或传出去了', !menu() && !leaked && !$$('.row.target').length)
    rightClick(`${API}/docs`)
    document.body.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    check('点别处没收起', !menu())

    pick(`${API}/docs`, '粘贴')
    await told('没有文件时的提示', /没有文件/)
    pick(`${API}/docs`, '复制路径')
    await until('复制路径', () => copied === `${API}/docs`)
    // 自测时不真的弹出来，要运行的命令会当成报错传回来
    pick(`${API}/带 空格`, '在资源管理器中打开')
    await told('打开文件夹', /^explorer\.exe "\\\\wsl\.localhost\\.+\\api\\带 空格"$/)
    pick(`${API}/README.md`, '在资源管理器中打开')
    await told('打开并选中文件', /^explorer\.exe \/select,"\\\\wsl\.localhost\\.+\\api\\README\.md"$/)

    const list = async (path: string) => (await bridge.call<{ entries: { n: string }[] }>('list', { path })).entries.map((e) => e.n).join()
    pick(`${API}/README.md`, '复制')
    await sleep(200)
    pick(`${API}/docs`, '粘贴')
    await until('粘贴后展开，看得到文件', () => visible(`${API}/docs/README.md`))
    pick(`${API}/docs`, '粘贴')
    await until('重名的另起名字', () => visible(`${API}/docs/README - 副本.md`))
    const undo = () => document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'z', code: 'KeyZ', ctrlKey: true, bubbles: true, cancelable: true }))
    // 链接的名字和原始文件不同：粘贴出来是链接的名字
    run(`ln -s ../README.md '${API}/src/别名.md'`)
    const closed = !row(`${API}/src`)!.classList.contains('open')
    if (closed) row(`${API}/src`)!.click()
    await until('看得到链接', () => visible(`${API}/src/别名.md`))
    pick(`${API}/src/别名.md`, '复制')
    pick(`${API}/src`, '粘贴')
    await until('粘贴出来是链接的名字', () => visible(`${API}/src/别名 - 副本.md`))
    undo()
    run(`rm '${API}/src/别名.md'`)
    await until('收拾掉', () => !row(`${API}/src/别名 - 副本.md`) && !row(`${API}/src/别名.md`))
    if (closed) row(`${API}/src`)!.click()
    pick(API, '复制')
    pick(`${API}/docs`, '粘贴')
    await told('不能粘贴到自己里面', /它自己里面/)
    pick(`${API}/带 空格`, '复制')
    pick(`${API}/docs`, '粘贴')
    await until('粘贴文件夹', () => visible(`${API}/docs/带 空格`))

    // 删除：先问；进临时目录，Ctrl+Z 一步步撤回，粘贴也能撤
    const pasted = 'README - 副本.md,README.md,带 空格'
    const docs = async () => (await list(`${API}/docs`)).split(',').toSorted().join()
    const later = async (what: string, want: string) => { for (let i = 0; (await docs()) !== want; i++) { check(`${what}：${await docs()}`, i < 100); await sleep(50) } }
    row(`${API}/docs/带 空格`)!.click()
    await until('展开', () => visible(`${API}/docs/带 空格`) && row(`${API}/docs/带 空格`)!.classList.contains('open'))
    pick(`${API}/docs/带 空格`, '删除')
    check(`问的不对：${dialog.title}`, dialog.title === '要删除「带 空格」和里面的所有内容吗？' && document.activeElement?.textContent === '删除')
    check('小窗开着，Ctrl+Z 还能撤销', (undo(), await sleep(300), (await docs()) === pasted))
    dialog.press('取消')
    await sleep(300)
    check('取消了还删，或焦点没回终端', !dialog.title && (await docs()) === pasted && !!document.activeElement?.closest('#terms'))
    pick(`${API}/docs/带 空格`, '删除')
    dialog.press('删除')
    await until('文件夹删掉', () => !row(`${API}/docs/带 空格`))
    check('删掉的没化成光点', document.hidden || !!document.querySelector('.dust'))
    pick(`${API}/docs/README.md`, '删除')
    dialog.press('删除')
    await until('删掉', () => !row(`${API}/docs/带 空格`) && !row(`${API}/docs/README.md`))
    check('撤销被终端拿走了', !undo())
    await until('撤销一步', () => visible(`${API}/docs/README.md`) && !row(`${API}/docs/带 空格`))
    undo()
    await until('撤销两步', () => visible(`${API}/docs/带 空格`))
    // 放回来的文件夹继续跟着磁盘更新
    row(`${API}/docs/带 空格`)!.click()
    await until('放回来的能展开', () => row(`${API}/docs/带 空格`)!.classList.contains('open'))
    run(`touch '${API}/docs/带 空格/x'`)
    await until('放回来的继续更新', () => visible(`${API}/docs/带 空格/x`))
    // 点过终端以后，Ctrl+Z 归终端
    document.getElementById('terms')!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true }))
    let passed = false
    const block = (e: KeyboardEvent) => { passed = true; e.stopImmediatePropagation(); e.preventDefault() } // 到这里就够了，不真的发给终端
    document.addEventListener('keydown', block, true)
    undo()
    document.removeEventListener('keydown', block, true)
    await sleep(300)
    check('终端里的 Ctrl+Z 被抢走了', passed && (await docs()) === pasted)
    // 点回左侧，接着撤三次粘贴；多按一次也不会传给终端
    row(`${API}/docs`)!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
    undo(); undo(); undo()
    await later('撤销粘贴', '')
    check('多按的传给了终端', !undo())
    await sleep(200)
    check(`不该报错：${dialog.detail}`, !dialog.title)
    row(`${API}/docs`)!.click()
  } finally {
    setTransport(transport)
  }
}
