// 自测连服务器：像用户那样添加一台，指纹、密码错、装 deck 都走一遍；再在同一个窗口里看两台机器互不影响：终端、断线重连、折叠、断开又连回来、移出侧栏、换外观、移除
import type { Bridge } from './bridge'
import type { Fleet } from './fleet'
import { carryTest } from './selftest-carry'
import { farTest } from './selftest-far'
import { dialog, sleep, text, until } from './selftest'
import type { Session } from './sessions'

const $ = <T extends HTMLElement>(css: string) => document.querySelector<T>(css)!
const all = (css: string) => [...document.querySelectorAll<HTMLElement>(css)]
function check(what: string, ok: boolean) { if (!ok) throw new Error(what) }
const press = (name: string) => all('dialog.server button').find((b) => b.textContent === name)!.click()
const PASSWORD = '.login > .way:not([hidden]) > input'
const title = () => $('dialog.server h2')?.textContent ?? ''
const error = () => $('dialog.server .error')?.textContent ?? ''
const type = (name: string, value: string) => {
  const input = all('dialog.server label').find((l) => l.firstElementChild!.textContent === name)!.querySelector('input')!
  input.value = value
  input.dispatchEvent(new Event('change'))
}

const HOME = '/tmp/deck-web-places/home', PROJECT = `${HOME}/项目`
const connected = '已连接', heads = () => all('#trees .machine-head').filter((h) => h.offsetParent)
/** 右键一台的组头，选一项 */
function menu(head: HTMLElement, name: string) {
  head.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 80, clientY: 200 }))
  all('.menu button').find((b) => b.textContent === name)!.click()
}
async function listed(n: number) {
  $('.connect').click()
  await until(`列表里有 ${n} 台`, () => all('.place').length === n)
  return all('.place')
}
const run = (s: Session, line: string) => s.view.term.input(`${line}\r`)

/** 打开添加服务器的窗口，把整串贴进去，拆到各格 */
async function fill(port: string, name: string) {
  $('.add-server').click()
  await until('连接窗口', () => !!$('dialog.server[open]'))
  check('列表没收起', !$('.places'))
  await until('找完密钥', () => all('.keys button').length > 0)
  type('地址', `ssh -p ${port} me@127.0.0.1`)
  type('名字', name)
  const values = all('.pair input').map((i) => (i as HTMLInputElement).value)
  check(`地址没拆对：${values}`, values.join() === ['127.0.0.1', port, 'me', name].join())
  press('密码')
  await until('密码框', () => !!$(PASSWORD)?.offsetParent)
}

/** 填密码、连接、认下指纹 */
async function login(password: string, first: boolean) {
  $<HTMLInputElement>(PASSWORD).value = password
  press('连接')
  if (!first) return
  await until('先确认指纹', () => title() === '第一次连这台服务器')
  check('没显示指纹', /^SHA256:.{43}$/.test($('.print').textContent!))
  press('信任并连接')
}

export async function placesTest(bridge: Bridge, fleet: Fleet, out: Record<string, unknown>) {
  const { port } = await bridge.call<{ port: string }>('test:server')
  const here = fleet.get('')!, far = () => fleet.stations.find((s) => s.id)!
  await until('本机的终端', () => !!here.sessions.active && text(here.sessions.active).trim() !== '')
  const mine = here.sessions.active!
  check('只有本机时不该有组头', !heads().length)
  const [only] = await listed(1)
  check(`本机写得不对：${only!.innerText}`, only!.innerText.includes('本机') && only!.innerText.includes(connected))

  // 添加：密码填错了留着重填，连上了就收起，分组出来，切过去
  await fill(port, '测试机')
  out.keysFound = all('.key-file').length
  check('没替它挑一个外观', all('.looks [aria-pressed=true]').length === 1)
  await login('错的', true)
  await until('说密码不对', () => error().includes('密码不对'))
  check('填过的没留着', $<HTMLInputElement>('.pair input').value === '127.0.0.1')
  const began = performance.now(), steps: string[] = []
  bridge.on('place-step', ({ step }) => steps.push(step))
  await login('密码 1', false)
  await until('连上后窗口收起', () => !$('dialog.server'), 20000)
  out.addMs = Math.round(performance.now() - began)
  check(`步骤不对：${steps}`, steps.join() === 'login,check,install,open')
  await until('分组出来，切过去', () => heads().length === 2 && fleet.current === far() && far().on)
  check('组头不对', heads()[1]!.innerText.includes('测试机') && heads()[1]!.classList.contains('current') && !heads()[0]!.classList.contains('current'))
  check('外观没标上', $('#terms').dataset.look === String(far().machine.look) && far().machine.look > 0)

  // 用组头上的加号添加工作台，说明加到哪台
  heads()[1]!.querySelector<HTMLElement>('[aria-label$=添加工作台]')!.click()
  await until('说明加到哪台', () => !!$('.add .to').offsetParent && $('.add .to').innerText.includes('测试机'))
  const input = $<HTMLInputElement>('.add input')
  input.value = '~/项目'
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }))
  await until('服务器上的终端', () => far().sessions.workspace === PROJECT && !!far().sessions.active)
  const s = far().sessions.active!
  await until('提示符', () => text(s).trim() !== '')
  run(s, 'expr 40 + 2; echo "家 $HOME"')
  await until('终端能用', () => /^42$/m.test(text(s)) && new RegExp(`^家 ${HOME}$`, 'm').test(text(s)))
  check(`会话编号重了：${mine.sid}，${s.sid}`, s.sid !== mine.sid && fleet.holding(s.sid) === far() && fleet.holding(mine.sid) === here)
  const rows = far().folders.el.querySelectorAll<HTMLElement>('.workspace > .row')
  check('工作台没归到那一组', rows.length === 1 && rows[0]!.title === PROJECT)

  // 断线：说一声是哪台，自己连回来，终端还是那个，断着时的输出补上。本机照常
  const bar = $('#offline')
  const cut = () => run(s, '(sleep 1; echo 断着时也在跑) & kill -USR1 $SSHTEST_PID')
  cut()
  await until('断线说明', () => !!bar.offsetParent)
  const since = performance.now()
  out.offline = bar.querySelector('span')!.textContent
  check(`没说是哪台：${out.offline}`, String(out.offline).includes('测试机'))
  await until('组头变了', () => heads()[1]!.dataset.state !== 'on' && heads()[0]!.dataset.state === 'on')
  run(mine, 'expr 50 + 5')
  await until('本机不受影响', () => /^55$/m.test(text(mine)))
  await until('自己连回来', () => !bar.offsetParent && far().on, 10000)
  out.backMs = Math.round(performance.now() - since)
  await until('补上输出', () => /断着时也在跑$/m.test(text(s)))
  check('换了终端', far().sessions.list.length === 1 && far().sessions.active === s)

  // 人在本机时它断了：只看组头，不出断线条，标签还是本机的
  here.folders.el.querySelector<HTMLElement>('.workspace > .row')!.click()
  check('没切回本机', fleet.current === here && here.sessions.active === mine && $('#terms').dataset.look === '0' && mine.view.el.classList.contains('active') && !s.view.el.classList.contains('active'))
  run(s, 'clear')
  cut()
  await until('它断了', () => !far().on)
  check('不该出断线条', !bar.offsetParent && all('#tabs .tab').length === 1)
  await until('它连回来', () => far().on, 10000)
  check('把人拉走了', fleet.current === here)
  run(s, 'clear; uname -sr; pwd')

  await carryTest(bridge, mine, s, '/tmp/deck-web-places', PROJECT)
  run(s, 'clear; uname -sr; pwd')

  // 折叠、展开
  const fold = () => heads()[1]!.querySelector<HTMLElement>('.fold')!.click(), row = far().folders.el.querySelector<HTMLElement>('.workspace > .row')!
  fold()
  await until('折叠', () => !row.offsetParent && heads()[1]!.classList.contains('folded'))
  fold()
  await until('展开', () => !!row.offsetParent)
  await sleep(600)
  await bridge.call('test:shot', { arg: 'both' })

  // 点开关断开：还列着，不自己连回来；再点一下连上，终端还是那个
  const power = () => heads()[1]!.querySelector<HTMLElement>('[aria-label^=连接], [aria-label^=断开]')!
  fleet.go(far())
  power().click()
  await until('断开了', () => far().machine.state === 'paused' && heads()[1]!.innerText.includes('未连接'))
  await sleep(1500) // 自动重连最快一秒
  check(`断开后不对：${far().machine.state}，${bar.innerText}`, far().machine.state === 'paused' && bar.innerText.includes('已断开 测试机') && here.on)
  await bridge.call('test:shot', { arg: 'paused' })
  power().click()
  await until('又连上，终端还是那个', () => far().on && !bar.offsetParent && far().sessions.active === s, 10000)

  // 移出侧栏：分组没了，和只有本机时一样；从列表里点一下连回来，终端还在
  menu(heads()[1]!, '移出侧栏')
  await until('移出了', () => fleet.stations.length === 1 && !heads().length)
  const [, saved] = await listed(2)
  check(`列表里写得不对：${saved!.innerText}`, saved!.innerText.includes('测试机') && saved!.innerText.includes(`me@127.0.0.1:${port}`) && !saved!.innerText.includes(connected))
  saved!.querySelector<HTMLElement>('.go')!.click()
  await until('又连上，切过去', () => fleet.current === far() && far().on && far().sessions.active?.sid === s.sid, 10000)
  await until('终端里的字还在', () => text(far().sessions.active!).includes(PROJECT))
  // 命令行再启动一次，转到这个窗口，切到它
  const { id } = far()
  fleet.go(here)
  await bridge.call('test:ssh', { arg: id })
  await until('--ssh 切过来', () => fleet.current.id === id)

  // 只换外观，不用重新登录；编辑到一半取消，什么都没变
  const edit = async () => { (await listed(2))[1]!.querySelector<HTMLElement>('[aria-label^=编辑]')!.click(); await until('编辑窗口', () => title() === '编辑服务器') }
  const look = far().machine.look
  await edit()
  all('.looks button').find((b) => b.ariaPressed === 'false')!.click()
  press('保存')
  await until('换了外观', () => !$('dialog.server') && far().machine.look !== look && far().on)
  await edit()
  type('名字', '改过的')
  press('取消')
  await until('窗口收起', () => !$('dialog.server'))
  check('取消了却改了', far().machine.label === '测试机')

  // 移除：先断开
  ;(await listed(2))[1]!.querySelector<HTMLElement>('[aria-label^=移除]')!.click()
  await until('问一句', () => dialog.title.includes('移除服务器「测试机」'))
  dialog.press('移除')
  await until('移除了', () => fleet.stations.length === 1 && fleet.current === here)
  await sleep(300)
  check('列表里还有', (await listed(1)).length === 1)

  // 再加回来，两台都连着，留着给截图看
  await fill(port, '测试机')
  await login('密码 1', true)
  await until('又连上', () => !$('dialog.server') && !!far()?.on && fleet.current === far(), 20000)
  await until('终端接回来', () => !!far().sessions.active && text(far().sessions.active!).includes(PROJECT))

  await farTest(bridge, fleet)

  // 两台都有事：本机在跑程序，服务器上的在等审批。卡片上标明是哪台
  await listed(2)
  await sleep(500)
  await bridge.call('test:shot', { arg: 'list' })
  $('.connect').click()
  await edit()
  await sleep(700)
  await bridge.call('test:shot', { arg: 'edit' })
  press('取消')
  await until('窗口收起', () => !$('dialog.server'))
  run(mine, 'clear; sleep 60')
  const event = JSON.stringify({ hook_event_name: 'PermissionRequest', tool_name: 'Bash', tool_input: { command: 'systemctl restart api' } })
  run(far().sessions.active!, `clear; printf %s '${event}' | ~/.local/bin/deck hook; command cat`)
  await until('服务器上的在等审批', () => far().sessions.active!.alert?.kind === 'approval')
  await until('本机的在跑', () => mine.run)
  await sleep(500)
  bridge.send('test:dock', { js: `document.getElementById('bar').click()` })
  await sleep(800)
}
