// 自测资源管理器右键打开：带着文件夹启动、写和删菜单项、照菜单里的命令再启动一次。注册表写在单独的测试位置
import type { Bridge } from './bridge'
import { closeWindow, sleep, text, until } from './selftest'
import type { Sessions } from './sessions'

const ROOT = '/tmp/deck-web-explorer', LAST = `${ROOT}/last`, WSL = `${ROOT}/中文 目录`
const VERBS = ['\\Directory\\shell\\Deck', '\\Directory\\Background\\shell\\Deck']
const OLD = '\\Directory\\shell\\Other', OLD_BACK = '\\Directory\\Background\\shell\\Other'

const rows = () => [...document.querySelectorAll<HTMLElement>('.workspace > .row')].map((r) => r.title)
function check(what: string, ok: boolean) { if (!ok) throw new Error(what) }

export async function explorerTest(bridge: Bridge, sessions: Sessions, out: Record<string, unknown>) {
  const go = <T = null>(op: string, arg = '') => bridge.call<T>('test:explorer', { op, arg })
  const opened = async (path: string, n: number) => {
    await until(`打开 ${path}`, () => sessions.workspace === path && sessions.list.length === n && sessions.active?.cwd === path)
    const s = sessions.active!
    await until('提示符', () => text(s).trim() !== '')
  }

  // 没开着时：直接打开那个文件夹，上次的工作台还在；不占着文件夹
  const { cwd, dir } = await go<{ cwd: string; dir: string }>('where')
  const mnt = `/mnt/${dir[0]!.toLowerCase()}${dir.slice(2).replaceAll('\\', '/')}`
  await opened(`${mnt}/冷 启动`, 1)
  check(`工作台不对：${rows()}`, rows().join() === `${LAST},${mnt}/冷 启动`)
  check(`占着文件夹：${cwd}`, !cwd.includes('冷 启动'))

  // 默认没有；开、换位置后更新、关，都不碰别的程序的
  const read = () => go<Record<string, string>>('read')
  await go('old', OLD)
  await go('old', OLD_BACK)
  const before = JSON.stringify(await read())
  await go('refresh')
  check('没开过却写了菜单', JSON.stringify(await read()) === before)
  await go('set', 'on')
  const on = await read()
  out.command = on[`${VERBS[0]}\\command:`]
  for (const v of VERBS) {
    check(`${v} 不对`, on[`${v}:`] === '使用 Deck 打开' && on[`${v}:Icon`] === /^"[^"]+"/.exec(on[`${v}\\command:`] ?? '')?.[0] && /^"[^"]+\\DeckWeb\.exe" .* "%V"$/.test(on[`${v}\\command:`] ?? ''))
  }
  check('多写或少写了', Object.keys(on).length === 8 && on[`${OLD}:`] === 'old' && on[`${OLD_BACK}:`] === 'old')
  await go('old', `${VERBS[0]}\\command`)
  await go('refresh')
  check('启动时没更新命令', JSON.stringify(await read()) === JSON.stringify(on))

  // 开着、窗口收起时：转给这个窗口并显示出来
  const where = () => { const p = Promise.withResolvers<boolean>(); shown = p.resolve; bridge.send('test:where'); return p.promise }
  let shown = (_: boolean) => {}
  bridge.on('where', (e) => shown(e.main))
  closeWindow()
  await sleep(300)
  check('窗口没收起', !(await where()))
  const { distro } = await bridge.call<{ distro: string }>('hello')
  const t = performance.now()
  await go('run', `\\\\wsl.localhost\\${distro}${WSL.replaceAll('/', '\\')}`)
  await opened(WSL, 2)
  out.openMs = Math.round(performance.now() - t)
  check('窗口没显示出来', await where())
  await go('run', `${dir}\\盘 上`)
  await opened(`${mnt}/盘 上`, 3)

  // 已经是工作台的只切过去
  await go('run', `${dir}\\冷 启动`)
  await opened(`${mnt}/冷 启动`, 3)
  check(`重复添加了：${rows()}`, rows().length === 4)

  // 打不开的说明原因（留着给截图看）
  await go('run', '\\\\nas\\share')
  const error = document.querySelector<HTMLElement>('.add .error')!
  await until('说明为什么打不开', () => /只支持/.test(error.textContent!) && !!error.offsetParent)
  check('打不开的也加进去了', rows().length === 4)

  await go('set', 'off')
  check('没删干净', JSON.stringify(await read()) === before)
  await go('set', 'off') // 本来就没有时也不报错
}
