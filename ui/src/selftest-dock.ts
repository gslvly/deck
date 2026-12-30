// 自测右下角入口，外加开真实的 claude（不发消息）核对标题
import type { Bridge, Events } from './bridge'
import { closeWindow, sleep, text, until } from './selftest'
import type { Session, Sessions } from './sessions'

/** 右下角入口：关主窗口后会话照跑，真实 hook → 卡片 → 点按钮 → 终端收到按键。最后留一张卡片和展开的列表供截图 */
export async function dockTest(bridge: Bridge, sessions: Sessions, s: Session, out: Record<string, unknown>) {
  const { term } = s.view
  // 第二个标签里开 claude
  const claude = await sessions.open('~/deck')
  await sleep(1200)
  claude.view.term.input('CLAUDE_CONFIG_DIR=/tmp/deck-web-claude ANTHROPIC_BASE_URL=http://127.0.0.1:9 ANTHROPIC_AUTH_TOKEN=x CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 DISABLE_AUTOUPDATER=1 claude\r') // 用临时的设置，不碰用户的
  await until('claude 界面', () => /Claude Code/.test(text(claude)), 20000)
  await sleep(3000)
  out.claudeFg = claude.fg
  out.claudeTitle = claude.title
  if (!claude.busy || claude.run) throw new Error('claude 打开着没干活，不该算运行中')
  out.tabs = sessions.list.length

  let resolve = (_e: Events['where']) => {}
  bridge.on('where', (e) => resolve(e))
  const where = () => new Promise<Events['where']>((r) => { resolve = r; bridge.send('test:where') })
  const dock = (js: string) => bridge.send('test:dock', { js })
  const click = (text: string) => dock(`[...document.querySelectorAll('.card button')].find((b) => b.textContent === '${text}').click()`)
  let card = 0
  bridge.on('state', (e) => { card = e.sessions.filter((x) => x.card).length })
  const hook = (event: object) => `printf %s '${JSON.stringify(event)}' | ~/deck/bin/deck hook`
  const approval = hook({ hook_event_name: 'PermissionRequest', tool_name: 'Bash', tool_input: { command: 'npm test' } })
  const lines = (re: RegExp) => text(s).match(re)?.length ?? 0

  const idle = await where()
  out.dockIdle = idle
  if (!idle.dock || idle.w > 240) throw new Error('入口没有以小条显示')
  if (idle.focus || idle.movedByUser) throw new Error('抢了焦点，或者把自己摆的位置当成用户拖的')

  closeWindow()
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

  // 卡片化成光点飞走以后，窗口要缩回小条
  let small = await where()
  for (let i = 0; i < 20 && small.h > 50; i++) { await sleep(100); small = await where() }
  if (small.w > 240 || small.h > 50) throw new Error(`卡片收起后窗口没缩回去：${small.w}×${small.h}`)
  term.input(`clear; ${approval}; command cat -v\r`)
  await until('第二张卡片', () => card === 1)
  click('回复')
  dock(`{ const i = document.querySelector('.card input'); i.value = '用中文回复'; i.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' })) }`)
  await until('终端收到回复', () => /\^\[/.test(text(s)) && /用中文回复|M-/.test(text(s)))
  term.input('\x03')

  // 审批超时、自动处理了：程序报「接着干活」，没人碰键盘，卡片也自己收起
  const alert = () => s.alert?.kind
  const status = (state: string) => `printf '\\033]7501;state=${state}\\007'`
  await sleep(300)
  term.input(`clear; ${status('blocked')}; ${approval}; sleep 1; ${status('working')}; sleep 1\r`)
  await until('在等人时有卡片', () => card === 1)
  if (alert() !== 'approval') throw new Error('应该是待审批')
  await until('有结果了卡片自己收起', () => card === 0, 5000)
  if (alert()) throw new Error('有结果了还是待审批')

  await sleep(300)
  sessions.activate(claude)
  term.input(`clear; ${hook({ hook_event_name: 'Stop' })}\r`)
  await until('完成卡片', () => card === 1)
  // 用户的鼠标可能停在右下角，也可能正好经过，那样本来就要重新计时。这张卡片不理会真鼠标
  await sleep(500)
  dock(`{ const c = document.querySelector('.card'); if (c.matches(':hover')) c.onmouseleave(); c.onmouseenter = c.onmouseleave = null }`)
  await until('完成卡片自己收起', () => card === 0, 12000)
  if (alert() !== 'done') throw new Error('卡片收起后状态点也没了')

  // 长命令只露出要批的那句，留着给截图看
  const command = `cd ui\n${'node build.mjs\n'.repeat(40)}rm -rf "$OUT"/*`
  term.input(`clear; ${hook({ hook_event_name: 'PermissionRequest', tool_name: 'Bash', permission_mode: 'bypassPermissions', tool_input: { command, description: '清掉旧的产物再重新构建' } })}\r`)
  await until('第四张卡片', () => card === 1)
  if (s.alert?.detail !== 'rm -rf "$OUT"/*\n⋯ 另有 41 行') throw new Error(`卡片上没说清在批什么：${s.alert?.detail}`)
  let painted = false
  bridge.on('enter', () => { requestAnimationFrame(() => { painted = document.documentElement.classList.contains('calm') && document.getElementById('body')!.getAnimations().length > 0 }) })
  click('查看')
  await sleep(900)
  if (!painted) throw new Error('打开主窗口没有动画')
  if (!(await where()).solid) throw new Error('主窗口淡入完了还是半透明的')
  out.openedMain = (await where()).main && sessions.active === s
  if (card !== 1) throw new Error('主窗口不在前台，卡片却收起了')
  if (!out.openedMain) throw new Error('点「查看」没有打开对应会话')
  // 列表平滑展开、收起：收的时候窗口要等外框收完才缩，不然会先被裁掉
  const bar = () => dock(`document.getElementById('bar').click()`), folded = await where()
  bar()
  await sleep(500)
  const opened = await where()
  bar()
  await sleep(60)
  const closing = await where()
  await sleep(600)
  const closed = await where()
  if (opened.h <= folded.h || closing.h !== opened.h || closed.h !== folded.h) throw new Error(`入口没有平滑展开收起：${[folded, opened, closing, closed].map((b) => b.h)}`)
  // 空终端不列；里面跑起东西才列出来，结束了又不列
  const bare = await sessions.open('~/deck')
  let empty: boolean | undefined
  bridge.on('state', (e) => { empty = e.sessions.find((x) => x.sid === bare.sid)?.empty })
  const listed = async (what: string, isEmpty: boolean, h: (h: number) => boolean) => {
    await until(what, () => empty === isEmpty, 6000)
    await sleep(500)
    const now = await where()
    if (!h(now.h)) throw new Error(`${what}，入口列得不对：原来高 ${opened.h}，现在 ${now.h}`)
  }
  bar()
  await listed('空终端', true, (h) => h === opened.h)
  bare.view.term.input('sleep 300\r')
  await listed('跑着东西', false, (h) => h > opened.h)
  bare.view.term.input('\x03')
  await listed('又空了', true, (h) => h === opened.h)
  bar()
  await sessions.close(bare)
  sessions.activate(s)
  await sleep(600)
  // 拖动：窗口自己跟着鼠标走，松手就停；松手时的那一下不算点击
  const mouse = (x: number, y: number, Held: boolean) => bridge.send('test:mouse', { data: { X: x, Y: y, Held } })
  const pointer = (type: string, x: number, buttons: number) => dock(`document.getElementById('bar').dispatchEvent(new PointerEvent('${type}', { bubbles: true, button: 0, buttons: ${buttons}, screenX: ${x}, screenY: 0 }))`)
  mouse(1000, 900, true)
  pointer('pointerdown', 0, 1)
  pointer('pointermove', 10, 1)
  await sleep(200)
  mouse(900, 850, true)
  await sleep(200)
  const dragged = await where()
  if (dragged.left - closed.left !== -100 || dragged.top - closed.top !== -50) throw new Error(`拖动时没跟着鼠标：${dragged.left - closed.left}, ${dragged.top - closed.top}`)
  mouse(900, 850, false)
  await sleep(100)
  mouse(700, 700, false)
  bar()
  await sleep(500)
  const dropped = await where()
  if (dropped.left !== dragged.left || dropped.top !== dragged.top) throw new Error('松手以后入口还在动')
  if (dropped.h !== closed.h) throw new Error('拖完松手，列表却打开了')
  if (!dropped.movedByUser) throw new Error('拖过的位置没记住')
  out.dragged = true
  pointer('pointerdown', 0, 1)
  bar()
  await sleep(500)
  out.dockOpen = await where()
  if ((await where()).w !== 360) throw new Error('入口宽度不对')
  if ((await where()).focus) throw new Error('入口抢了焦点')
}
