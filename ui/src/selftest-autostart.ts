// 自测开机自启：像登录后那样启动时只有右下角入口；开关只动自己的启动项。注册表写在单独的测试位置，系统不会读
import type { Bridge, Events } from './bridge'
import { closeWindow, sleep, text, until } from './selftest'
import type { Sessions } from './sessions'

const RUN = '\\Run:DeckWeb', APPROVED = '\\Explorer\\StartupApproved\\Run:DeckWeb'

function check(what: string, ok: boolean) { if (!ok) throw new Error(what) }

export async function autostartTest(bridge: Bridge, sessions: Sessions, out: Record<string, unknown>) {
  const go = <T = null>(op: string, arg = '') => bridge.call<T>('test:autostart', { op, arg })
  let resolve = (_: Events['where']) => {}
  bridge.on('where', (e) => resolve(e))
  const where = () => new Promise<Events['where']>((r) => { resolve = r; bridge.send('test:where') })
  const onlyDock = async (when: string) => {
    const w = await where()
    check(`${when}：应该只有右下角入口 ${JSON.stringify(w)}`, !w.main && w.dock && !w.focus)
  }

  // 这个窗口就是带着 --hidden 启动的；终端在后台照常开好
  await until('终端', () => !!sessions.active)
  const s = sessions.active!
  await until('提示符', () => text(s).trim() !== '')
  await sleep(1000)
  await onlyDock('启动后')
  const size = `${s.view.term.cols}x${s.view.term.rows}`
  out.hiddenSize = size

  // 默认关；没开过时启动不会写
  const read = () => go<Record<string, string>>('read')
  const enabled = () => go<boolean>('enabled')
  await go('others')
  const before = JSON.stringify(await read())
  check('默认应该是关的', !(await enabled()))
  await go('refresh')
  check('没开过却写了启动项', JSON.stringify(await read()) === before)

  await go('set', 'on')
  const on = await read()
  out.command = on[RUN]
  out.commandLength = on[RUN]?.length
  check('打开后没生效', await enabled())
  check('命令不对', /^"[^"]+\\DeckWeb\.exe" "--distro" .* "--hidden"$/.test(on[RUN] ?? ''))
  const { [RUN]: _, ...others } = on
  check('动了别的启动项', JSON.stringify(others) === before)

  // 程序换了位置：启动时更新命令
  await go('old')
  await go('refresh')
  check('启动时没更新命令', JSON.stringify(await read()) === JSON.stringify(on))

  // 任务管理器里禁用：显示成关，启动时不擅自打开；在这里重新打开才解除
  await go('enable')
  check('任务管理器里启用的应该算开着', await enabled())
  await go('disable')
  check('任务管理器里禁用了还显示开着', !(await enabled()))
  await go('refresh')
  check('启动时解除了用户的禁用', !(await enabled()) && !!(await read())[APPROVED])
  await go('set', 'on')
  check('重新打开后没解除禁用', await enabled() && JSON.stringify(await read()) === JSON.stringify(on))

  // 已经开着时又自启一次：不把窗口弹出来
  await go('run')
  await sleep(500)
  await onlyDock('再次自启后')

  await go('disable')
  await go('set', 'off')
  check('没删干净，或者动了别的', JSON.stringify(await read()) === before && !(await enabled()))
  await go('set', 'off') // 本来就没有时也不报错

  // 从入口打开主窗口，终端大小没变、能用
  const dock = (js: string) => bridge.send('test:dock', { js })
  let empty: boolean | undefined
  bridge.on('state', (e) => { empty = e.sessions[0]?.empty })
  s.view.term.input('sleep 300\r')
  await until('终端里跑着东西', () => empty === false)
  dock(`document.getElementById('bar').click()`)
  await sleep(300)
  dock(`document.querySelector('.item:not(.boss)').click()`)
  await sleep(500)
  check('从入口打不开主窗口', (await where()).main)
  check('显示后终端大小变了', `${s.view.term.cols}x${s.view.term.rows}` === size)
  s.view.term.input('\x03')
  s.view.term.input('expr 40 + 2\r')
  await until('终端能用', () => /^42$/m.test(text(s)))

  // 终端都空着，一个也不列，还能从入口回主窗口
  await until('终端空了', () => empty === true)
  closeWindow()
  await sleep(500)
  await onlyDock('终端都空着时')
  dock(`document.getElementById('bar').click()`)
  await sleep(300)
  dock(`document.querySelector('.item.home').click()`)
  await sleep(500)
  check('终端都空着时，从入口打不开主窗口', (await where()).main)

  // 一个终端都没有时，入口里还列着「秘书」，点它打开主窗口
  s.view.term.input(' exit\r')
  await until('终端都关了', () => !sessions.active)
  closeWindow()
  await sleep(500)
  await onlyDock('关窗后')
  dock(`document.getElementById('bar').click()`)
  await sleep(500)
  const listed = await where()
  check('没有终端时，入口里没列出秘书', listed.h > 60 && !listed.main)
  dock(`document.querySelector('.item.boss').click()`)
  await sleep(500)
  check('没有终端时，从入口打不开主窗口', (await where()).main)
  dock(`document.getElementById('bar').click()`) // 留着列表给截图看
  await sleep(500)
}
