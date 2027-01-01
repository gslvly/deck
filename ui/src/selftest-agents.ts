// 自测侧栏「智能体」模式。用同名的脚本冒充 claude、codex（会设标题、发真实 hook），目录由 scripts/verify.sh 备好
import type { Bridge } from './bridge'
import { sleep, text, until } from './selftest'
import { bright, flat, glowOf, lostTest, ring } from './selftest-light'
import type { Session, Sessions } from './sessions'

const ROOT = '/tmp/deck-web-agents'
const SHOP = `${ROOT}/shop`, BLOG = `${ROOT}/blog`, IDLE = `${ROOT}/idle`

const $ = (sel: string) => document.querySelector<HTMLElement>(sel)!
const $$ = (sel: string) => [...document.querySelectorAll<HTMLElement>(sel)]
const press = (e: HTMLElement) => e.dispatchEvent(new MouseEvent('mousedown', { button: 0, bubbles: true, cancelable: true }))
const rows = () => $$('#agents .agent').map((r) => ['.name', '.where', '.state'].map((c) => r.querySelector(c)!.textContent).join('|'))
const agent = (name: string) => $$('#agents .agent').find((r) => r.querySelector('.name')!.textContent === name)!
const group = (ws: string) => $$('#agents .group-name').find((r) => r.title === ws)!
const count = () => $('.modes .count')
/** 标题栏上写着什么 */
const sign = () => $('#sign').textContent
const mode = (name: string) => $$('.modes button').find((b) => b.textContent!.startsWith(name))!
function check(what: string, ok: boolean) { if (!ok) throw new Error(`${what}；列表：${rows().join(' / ')}`) }

export async function agentsTest(bridge: Bridge, sessions: Sessions, out: Record<string, unknown>) {
  const prompt = async (s: Session) => { await until('提示符', () => text(s).trim() !== ''); await sleep(800); return s }
  const run = (s: Session, cmd: string) => s.view.term.input(` ${cmd}\r`)
  const report = (s: Session, state: string) => s.view.term.input(`state=${state}\r`)
  const hook = (s: Session, event: object) => s.view.term.input(`${JSON.stringify(event)}\r`)

  await until('第一个终端', () => sessions.list.length === 1)
  const shop = await prompt(sessions.active!)
  check('没恢复成「智能体」模式', !!$('#agents').offsetParent && !$('#trees').offsetParent && mode('智能体').classList.contains('on'))
  check('没有智能体时应该有说明、没有数字', !!$('#agents p') && !count().textContent && $$('#agents .group-name').length === 3)

  // 列出来：有标题的、没标题的、在子目录里的；普通程序不算
  run(shop, `${ROOT}/claude 修复登录超时`)
  await until('claude 列出来', () => rows().join() === '修复登录超时|claude|')
  const blog = await prompt(await sessions.openIn(BLOG, `${BLOG}/web`))
  run(blog, `${ROOT}/codex`)
  const plain = await prompt(await sessions.openIn(BLOG, BLOG))
  run(plain, 'sleep 600')
  await until('sleep 跑起来', () => plain.busy)
  await until('codex 列出来', () => rows().join() === '修复登录超时|claude|,codex|web|')
  check('没归到各自的工作台', !!group(SHOP).parentElement!.contains(agent('修复登录超时')) && !!group(BLOG).parentElement!.contains(agent('codex')))
  check('总数不对', count().textContent === '2' && !$('#agents p'))
  // 智能体打开着没干活不算运行中，说在干活了马上算上
  report(shop, 'idle')
  report(blog, 'idle')
  await until('没干活的不算', () => sign() === '1 运行中' && !shop.run && !blog.run && !agent('codex').querySelector('.dot.busy'))
  report(shop, 'working')
  report(blog, 'working')
  await until('干活的算上', () => sign() === '3 运行中' && !!agent('codex').querySelector('.dot.busy'), 1200)
  // agy 不设窗口标题，只在报状态时带上
  report(blog, 'working:title=5YaZ5pyI5oql')
  await until('状态里带的标题', () => agent('写月报')?.querySelector('.where')!.textContent!.includes('codex') && rows().length === 2)
  report(blog, 'working')
  await until('标题撤掉了', () => rows()[1] === 'codex|web|')
  check('普通终端不该有选中的智能体', !$('.agent.current') && group(BLOG).classList.contains('current'))

  // 点一下切到它的工作台和标签
  press(agent('修复登录超时'))
  check('没切到 claude', sessions.active === shop && sessions.workspace === SHOP && $$('#tabs .tab').length === 1 && agent('修复登录超时').classList.contains('current'))
  press(agent('codex'))
  check('没切到 codex', sessions.active === blog && sessions.workspace === BLOG && $$('#tabs .tab').length === 2 && $('#tabs .tab.active .name').textContent === 'codex')
  // 光画出来了：在忙是冷光；激活的标签是一块玻璃，比旁边的亮
  check('标题栏没画出光', !flat())
  plain.view.term.input('\r') // 出点声，免得正好静下来，不画了
  await sleep(700)
  const cool = await ring(), [on, off] = [await glowOf($('#tabs .tab.active')), await glowOf($('#tabs .tab:not(.active)'))]
  check(`在忙时圈应该是冷光：${cool}`, bright(cool) > 40 && cool[2] > cool[0])
  check(`激活的标签不比别的亮：${on}，${off}`, bright(on) > bright(off) + 12)
  await lostTest(() => bridge.call('test:shot', { arg: 'lost' }))
  press(group(IDLE))
  await until('点工作台也能切过去', () => sessions.workspace === IDLE && sessions.active?.ws === IDLE)

  // 状态
  hook(blog, { hook_event_name: 'Stop' })
  await until('已完成', () => rows()[1] === 'codex|web|已完成' && count().classList.contains('done') && sign() === '1 已完成')
  hook(shop, { hook_event_name: 'PermissionRequest', tool_name: 'Bash', tool_input: { command: 'npm test' } })
  await until('待审批', () => rows()[0] === '修复登录超时|claude|待审批' && count().classList.contains('approval') && sign() === '1 待审批')
  await sleep(900)
  const warm = await ring()
  check(`等人时圈应该是暖光：${warm}`, bright(warm) > 40 && warm[0] > warm[2] * 1.4)
  out.light = { cool, warm, active: on, other: off }
  // 在跑但没输出的静下来；打字的回显不算动静，有输出才醒
  await until('没动静的静下来', () => plain.busy && plain.quiet)
  plain.view.term.input('x')
  await sleep(300)
  check('打字的回显把它叫醒了', plain.quiet)

  // 切到文件夹再切回来
  mode('文件夹').click()
  check('没切到「文件夹」', !!$('#trees').offsetParent && !$('#agents').offsetParent && $('.row.current').title === IDLE && count().textContent === '2')
  mode('智能体').click()
  check('没切回「智能体」', !$('#trees').offsetParent && rows().length === 2)

  // 退出后就不列了
  blog.view.term.input('\x03')
  await until('退出的消失', () => rows().length === 1 && count().textContent === '1')

  // 断线：程序都没了，列表马上清空；重连后再开的照常列出来
  const { pid } = await bridge.call<{ pid: number }>('hello')
  run(blog, `kill -9 ${pid}`)
  const offline = $('#offline')
  await until('断开提示', () => !offline.hidden)
  check(`断线后还列着，或标题栏没说：${sign()}`, !rows().length && !count().textContent && sign() === '未连接')
  offline.querySelector('button')!.click()
  await until('重新连上', () => offline.hidden && sessions.list.length === 4 && !sessions.list.includes(blog))
  const again = (cwd: string) => prompt(sessions.list.find((s) => s.cwd === cwd)!)
  const shop2 = await again(SHOP), blog2 = await again(`${BLOG}/web`)
  run(shop2, `${ROOT}/claude 修复登录超时`)
  run(blog2, `${ROOT}/codex 写一篇很长很长的标题看看会不会把侧栏撑开`)
  await until('又列出来', () => rows().length === 2)
  hook(blog2, { hook_event_name: 'Stop' })
  hook(shop2, { hook_event_name: 'PermissionRequest', tool_name: 'Bash', tool_input: { command: 'npm test' } })
  await until('状态又对上', () => rows()[0]!.endsWith('待审批') && rows()[1]!.endsWith('已完成'))
  press(agent('修复登录超时'))
  check('列表撑宽了', $('#agents').scrollWidth === $('#agents').clientWidth)
  out.agents = rows()
}
