// 自测秘书往服务器上派活：工人归到那台、染上那台的颜色，在卡片上审批；没连着时弹连接卡片，点了连接接着干，点了不连就取消。两头的 claude 都是假的
import type { Bridge, Door } from './bridge'
import type { Fleet } from './fleet'
import { sleep, text, until } from './selftest'
import type { Session } from './sessions'

const REPO = '/tmp/deck-web-places/home/shop/api', AT = '--at 测试机'
const $ = (css: string) => document.querySelector<HTMLElement>(css)!
const check = (what: string, ok: unknown) => { if (!ok) throw new Error(what) }

export async function farTest(bridge: Bridge, fleet: Fleet) {
  const far = fleet.current, here = fleet.get('')!, back = far.sessions.active!
  let doors: Door[] = []
  bridge.on('state', (e) => { doors = e.doors ?? [] })
  const shot = (name: string) => bridge.call('test:shot', { arg: name })
  const press = (name: string) => bridge.send('test:dock', { js: `[...document.querySelectorAll('.card:not(.leave) button')].find((b) => b.textContent === '${name}').click()` })
  const quiet = () => sleep(700) // 等入口那边画好、上一张飞走

  $('#secretary .row').click()
  await until('秘书开起来', () => fleet.current === here && here.sessions.active?.role === 'secretary')
  const boss = here.sessions.active!
  const says = (part: string) => until(`秘书「${part}」`, () => text(boss).replaceAll('\n', '').includes(part))
  const type = (s: Session, line: string) => s.view.term.input(`${line}\r`)
  await says('有什么要办的')
  type(boss, `deck task open ${AT} ${REPO.replace('/api', '')}`)
  await says('加好了工作台')

  const known = new Set(far.sessions.list)
  type(boss, `deck task run ${AT} --dir ${REPO} 审批改登录`)
  await until('服务器上的工人在等审批', () => far.sessions.list.some((s) => s.role === 'worker' && s.alert?.kind === 'approval'))
  const worker = far.sessions.list.find((s) => !known.has(s))!
  check('工人没归到那台', worker.cwd === REPO && worker.ws === REPO.replace('/api', '') && fleet.current === here && here.sessions.active === boss)
  await quiet()
  await shot('dock-far-worker')
  fleet.activate(worker.sid)
  await until('切到工人，颜色是那台的', () => fleet.current === far && $('#terms').dataset.look === String(far.machine.look))
  await sleep(300)
  await shot('far-worker')
  $('#secretary .row').click()
  press('允许')
  await says('做完了：审批改登录')

  // 没连着：说清要干什么，用户点了才连，连上接着派
  const power = () => far.heads[0]!.el.querySelector<HTMLElement>('[aria-label^=连接], [aria-label^=断开]')!
  const pause = async () => { power().click(); await until('断开了', () => far.machine.state === 'paused') }
  await pause()
  type(boss, `deck task run ${AT} --dir ${REPO} 改页脚`)
  await until('连接卡片', () => doors.length === 1 && doors[0]!.what.join().includes('改页脚') && doors[0]!.at === far.id)
  await quiet()
  check('没点就连了', far.machine.state === 'paused')
  await shot('dock-door')
  press('连接')
  await says('做完了：改页脚')
  check('连上了卡片还在', far.on && !doors.length)

  await pause()
  type(boss, `deck task run ${AT} --dir ${REPO} 改页眉`)
  await until('又是连接卡片', () => doors.length === 1)
  await quiet()
  press('不连')
  await says('用户没有连接 测试机')
  check('不连却连了', far.machine.state === 'paused' && !doors.length)
  power().click()
  await until('连回来', () => far.on, 10000)
  fleet.activate(back.sid)
}
