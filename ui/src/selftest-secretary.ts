// 自测秘书：侧栏和右下角的入口、信任卡片、卡片上回复、派工人、等审批、汇报、关了再开、新对话。claude 是假的（wsl/testdata/claude.sh），目录由 scripts/verify.sh 备好
import type { Bridge } from './bridge'
import type { Fleet } from './fleet'
import { dialog, sleep, text, until } from './selftest'
import type { Session } from './sessions'

const ROOT = '/tmp/deck-web-secretary', SHOP = `${ROOT}/shop`
const $ = (sel: string) => document.querySelector<HTMLElement>(sel)!
const check = (what: string, ok: unknown) => { if (!ok) throw new Error(what) }

export async function secretaryTest(bridge: Bridge, fleet: Fleet, out: Record<string, unknown>) {
  const { sessions } = fleet.current
  const shot = (name: string) => bridge.call('test:shot', { arg: name })
  const entry = $('#secretary .row')
  const find = (role: string) => sessions.list.find((s) => s.role === role)
  const type = (s: Session, line: string) => s.view.term.input(`${line}\r`)
  const says = (s: Session, part: string) => until(`「${part}」`, () => text(s).replaceAll('\n', '').includes(part))

  const dock = (js: string) => bridge.send('test:dock', { js })
  const press = (name: string) => dock(`[...document.querySelectorAll('.card:not(.leave) button')].find((b) => b.textContent === '${name}').click()`)
  const alert = (role: string, kind: string) => until(`${role} 的卡片 ${kind}`, () => sessions.list.some((s) => s.role === role && (s.alert?.subtype === kind || s.alert?.kind === kind)))
  const quiet = () => sleep(700) // 等入口那边画好、上一张飞走
  const config = async () => (await bridge.call<{ text: string }>('read', { path: `${ROOT}/config/.claude.json` })).text

  await until('工作台里的终端', () => sessions.active?.ws === SHOP)
  const box = entry.getBoundingClientRect()
  check('秘书应该在目录树上面', entry.offsetParent && box.bottom <= $('#trees').getBoundingClientRect().top + 1)
  check('还没点就开了', !find('secretary') && $('#secretary').classList.contains('asleep'))
  entry.click()
  await until('秘书开起来', () => sessions.active?.role === 'secretary')
  const boss = sessions.active!
  await alert('secretary', 'trust')
  await says(boss, '在屏幕右下角的卡片上选')
  boss.view.term.input('1\r')
  await quiet()
  await shot('dock-trust-secretary')
  check('没点就记上了信任', !(await config()).includes('/home"'))
  press('信任并开始')
  await says(boss, '有什么要办的')
  check('信任没记上，或者丢了别的', (await config()).includes(`${ROOT}/home"`) && (await config()).includes(`${SHOP}/api"`))
  check('没切到秘书', entry.classList.contains('current') && !$('.row.current[title]')?.closest('#trees') && $('#tabs .tab.active .name').textContent === '秘书')
  check('秘书那里不该有「新终端」', !$('#tabs .new').offsetParent)
  $('.modes button:not(.on)').click()
  check('「智能体」模式里没有秘书', entry.offsetParent)
  $('.modes button:not(.on)').click()

  type(boss, `deck task run --dir ${SHOP}/api 审批改登录`)
  await until('工人开起来，不抢屏', () => !!find('worker') && sessions.active === boss)
  const worker = find('worker')!
  check('工人没归到工作台', worker.ws === SHOP && worker.cwd === `${SHOP}/api`)
  await says(worker, '可以吗')
  type(boss, 'deck task send 1 1')
  await says(boss, '正在等用户审批')
  await sleep(400)
  check('字被当成按键了', !text(worker).includes('按了'))
  await shot('waiting')
  await quiet()
  await shot('dock-worker')
  fleet.activate(worker.sid)
  check('没切到工人', !entry.classList.contains('current') && document.querySelectorAll('#tabs .tab').length === 2 && $('#tabs .new').offsetParent)
  await sleep(300)
  await shot('worker')
  worker.view.term.input('1')
  await says(worker, '按了 1')
  entry.click()
  await says(boss, '做完了：审批改登录')

  // 没信任过的仓库：不信任就取消，再派再问
  type(boss, `deck task run --dir ${SHOP}/web 加个页脚`)
  await alert('worker', 'trust')
  await quiet()
  await shot('dock-trust')
  press('不信任')
  await says(boss, '取消了：用户不信任这个文件夹')
  check('不信任的终端还在', !sessions.list.some((s) => s.cwd === `${SHOP}/web`) && !(await config()).includes(`${SHOP}/web"`))
  type(boss, `deck task run --dir ${SHOP}/web 改页脚`)
  await alert('worker', 'trust')
  await quiet()
  press('信任并开始')
  await says(boss, '做完了：改页脚')
  check('工人做完又单独提醒了', !sessions.list.some((s) => s.role === 'worker' && s.alert))

  // 它说完了弹卡片，在卡片上回复
  type(boss, '登录修好了，测试也过了。博客的 RSS 放全文还是摘要？')
  await until('汇报的卡片', () => !!boss.alert?.message?.includes('放全文还是摘要'))
  await quiet()
  await shot('dock-report')
  press('回复')
  dock(`{ const i = document.querySelector('.card input'); i.value = '放摘要'; i.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' })) }`)
  await until('回复到了', () => text(boss).includes('● 放摘要') && !!boss.alert?.message?.includes('放摘要'))

  // 关了再开接着聊，另有新对话
  type(boss, '记住我')
  await sleep(500)
  $('#tabs .tab.active .close').click()
  await until('秘书关了', () => !find('secretary') && !$('#empty').hidden && $('#empty p').textContent!.includes('秘书没开着'))
  await until('外壳也知道了', () => $('#secretary').classList.contains('asleep') && !$('#empty button').hidden)
  await shot('closed')
  dock(`document.getElementById('bar').click()`)
  await quiet()
  await shot('dock-list')
  dock(`document.querySelector('.item.boss').click()`)
  await until('又开了', () => sessions.active?.role === 'secretary')
  await says(sessions.active!, '接着聊')
  const again = sessions.active!
  $('#secretary .act').click()
  await until('问一声', () => dialog.title.includes('新对话'))
  dialog.press('新对话')
  await until('换了一个', () => !!find('secretary') && find('secretary') !== again && sessions.active === find('secretary'))
  await says(sessions.active!, '你好')
  check('新对话还接着聊', !text(sessions.active!).includes('接着聊'))
  type(sessions.active!, `deck task ls`)
  await says(sessions.active!, '任务 1「审批改登录」')
  out.secretary = text(sessions.active!).trim().split('\n').slice(-6)
}
