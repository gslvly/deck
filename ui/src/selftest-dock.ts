// 自测右下角入口，外加开真实的 claude（不发消息）核对标题
import type { Bridge, Events } from './bridge'
import { sleep, text, until } from './selftest'
import type { Session, Sessions } from './sessions'

/** 右下角入口：关主窗口后会话照跑，真实 hook → 卡片 → 点按钮 → 终端收到按键。最后留一张卡片和展开的列表供截图 */
export async function dockTest(bridge: Bridge, sessions: Sessions, s: Session, out: Record<string, unknown>) {
  const { term } = s.view
  // 第二个标签里开 claude
  const claude = await sessions.open('~/deck-web')
  await sleep(1200)
  claude.view.term.input('claude\r')
  await until('claude 界面', () => /Claude Code/.test(text(claude)), 20000)
  await sleep(3000)
  out.claudeFg = claude.fg
  out.claudeTitle = claude.title
  out.tabs = sessions.list.length

  let resolve = (_e: Events['where']) => {}
  bridge.on('where', (e) => resolve(e))
  const where = () => new Promise<Events['where']>((r) => { resolve = r; bridge.send('test:where') })
  const dock = (js: string) => bridge.send('test:dock', { js })
  const click = (text: string) => dock(`[...document.querySelectorAll('.card button')].find((b) => b.textContent === '${text}').click()`)
  let card = 0
  bridge.on('state', (e) => { card = e.sessions.filter((x) => x.card).length })
  const hook = (event: object) => `echo '${JSON.stringify(event)}' | ~/deck-web/bin/deck hook`
  const approval = hook({ hook_event_name: 'PermissionRequest', tool_name: 'Bash', tool_input: { command: 'npm test' } })
  const lines = (re: RegExp) => text(s).match(re)?.length ?? 0

  const idle = await where()
  out.dockIdle = idle
  if (!idle.dock || idle.w > 200) throw new Error('入口没有以小条显示')
  if (idle.focus || idle.movedByUser) throw new Error('抢了焦点，或者把自己摆的位置当成用户拖的')

  bridge.send('test:close')
  await sleep(500)
  if ((await where()).main) throw new Error('关窗后主窗口还在')
  // 藏起来以后计时器不能被降速，输出也要照常处理
  const t = performance.now()
  for (let i = 0; i < 10; i++) await sleep(20)
  out.hiddenTimerMs = Math.round(performance.now() - t)
  term.input('clear; seq 1 300000 | tail -1\r')
  await until('藏着时照常输出', () => /^300000$/m.test(text(s)))

  term.input(`clear; ${approval}; command cat -v\r`)
  await until('审批卡片', () => card === 1)
  await sleep(400)
  out.dockCard = await where()
  click('允许')
  await until('终端收到 1', () => lines(/^1$/gm) === 1)
  term.input('\x03')
  await until('卡片收起', () => card === 0)

  // 卡片滑出去以后，窗口要缩回小条
  await sleep(500)
  const small = await where()
  if (small.w > 200 || small.h > 50) throw new Error(`卡片收起后窗口没缩回去：${small.w}×${small.h}`)
  term.input(`clear; ${approval}; command cat -v\r`)
  await until('第二张卡片', () => card === 1)
  click('回复')
  dock(`{ const i = document.querySelector('.card input'); i.value = '用中文回复'; i.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' })) }`)
  await until('终端收到回复', () => /\^\[/.test(text(s)) && /用中文回复|M-/.test(text(s)))
  term.input('\x03')

  await sleep(300)
  sessions.activate(claude)
  term.input(`clear; ${hook({ hook_event_name: 'Stop' })}\r`)
  await until('完成卡片', () => card === 1)
  // 用户的鼠标可能正好停在右下角，那样本来就不收，当作移开了
  await sleep(500)
  dock(`{ const c = document.querySelector('.card'); if (c?.matches(':hover')) c.onmouseleave() }`)
  await until('完成卡片自己收起', () => card === 0, 12000)
  if (s.alert?.kind !== 'done') throw new Error('卡片收起后状态点也没了')

  term.input(`${approval}\r`)
  await until('第四张卡片', () => card === 1)
  click('查看')
  await sleep(500)
  out.openedMain = (await where()).main && sessions.active === s
  if (card !== 1) throw new Error('主窗口不在前台，卡片却收起了')
  if (!out.openedMain) throw new Error('点「查看」没有打开对应会话')
  dock(`document.getElementById('bar').click()`)
  await sleep(400)
  out.dockOpen = await where()
  if ((await where()).w !== 360) throw new Error('入口宽度不对')
  if ((await where()).focus) throw new Error('入口抢了焦点')
}
