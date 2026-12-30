// 自测分几部分，各开一个窗口同时跑：terminal 量启动、按键回显、大量输出和中文宽度；folders、agents 测侧栏的两种模式；preview、markdown 测文件预览和编辑；explorer 测资源管理器右键打开；autostart 测开机自启；dock 测右下角入口；places 添加一台服务器，和本机放在一个窗口里用；secretary 测秘书派活；wire 故意弄坏页面和外壳之间的请求
import type { Bridge } from './bridge'
import type { Fleet } from './fleet'
import { agentsTest } from './selftest-agents'
import { autostartTest } from './selftest-autostart'
import { dockTest } from './selftest-dock'
import { explorerTest } from './selftest-explorer'
import { foldersTest } from './selftest-folders'
import { flat } from './selftest-light'
import { markdownTest } from './selftest-markdown'
import { placesTest } from './selftest-places'
import { previewTest } from './selftest-preview'
import { secretaryTest } from './selftest-secretary'
import { wireTest } from './selftest-wire'
import type { Session, Sessions } from './sessions'

export const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))
const stat = (a: number[]) => {
  const s = a.toSorted((x, y) => x - y)
  const at = (p: number) => +s[Math.min(s.length - 1, Math.floor(s.length * p))]!.toFixed(1)
  return { n: s.length, p50: at(0.5), p95: at(0.95), max: at(1) }
}
export const text = (s: Session) => {
  const b = s.view.term.buffer.active
  return Array.from({ length: b.length }, (_, i) => b.getLine(i)?.translateToString(true) ?? '').join('\n')
}
/** 点右上角的叉 */
export const closeWindow = () => document.querySelector<HTMLElement>('.caption .close')!.click()
/** 弹着的小窗：标题、说明，和按里面的哪个按钮 */
export const dialog = {
  get title() { return document.querySelector('dialog[open] h2')?.textContent ?? '' },
  get detail() { return document.querySelector('dialog[open] p')?.textContent ?? '' },
  press: (name: string) => [...document.querySelectorAll<HTMLElement>('dialog[open] button')].find((b) => b.textContent === name)!.click(),
}
export async function until(what: string, ok: () => boolean, ms = 15000) {
  for (const end = performance.now() + ms; !ok(); await sleep(10)) if (performance.now() > end) throw new Error(`等不到：${what}`)
}

export async function runSelfTest(part: string, bridge: Bridge, fleet: Fleet, started: number, add: (path: string) => Promise<void>) {
  const out: Record<string, unknown> = {}, { sessions } = fleet.get('')! // 除了 places，都只有本机
  const report = () => bridge.send('test:report', { data: out })
  try {
    out.readyMs = Date.now() - started
    if (part === 'folders') {
      await foldersTest(bridge, sessions, out)
      return report()
    }
    if (part === 'explorer') {
      await explorerTest(bridge, sessions, out)
      return report()
    }
    if (part === 'autostart') {
      await autostartTest(bridge, sessions, out)
      return report()
    }
    if (part === 'agents') {
      await agentsTest(bridge, sessions, out)
      return report()
    }
    if (part === 'secretary') {
      await secretaryTest(bridge, fleet, out)
      return report()
    }
    if (part === 'places') {
      await placesTest(bridge, fleet, out)
      return report()
    }
    if (part === 'preview' || part === 'markdown') {
      await (part === 'preview' ? previewTest : markdownTest)(bridge, sessions, out)
      return report()
    }
    await add('~/deck')
    await until('第一个终端', () => !!sessions.active)
    const s = sessions.active!
    const { term } = s.view
    await until('提示符', () => text(s).trim() !== '')
    out.promptMs = Date.now() - started
    out.renderer = s.view.renderer
    out.size = `${term.cols}x${term.rows}`
    if (flat()) throw new Error('标题栏没画出光')
    await sleep(1500)

    if (part === 'terminal') {
      await terminalTest(bridge, s, out)
      await reconnectTest(bridge, sessions, s)
    } else if (part === 'wire') await wireTest(bridge, sessions, s, out)
    else await dockTest(bridge, sessions, s, out)
  } catch (e) {
    out.error = String(e)
  }
  report()
}

async function terminalTest(bridge: Bridge, s: Session, out: Record<string, unknown>) {
  const { term } = s.view
  const rtt: number[] = []
  for (let i = 0; i < 100; i++) {
    const t = performance.now()
    await bridge.call('hello')
    rtt.push(performance.now() - t)
  }
  out.bridgeRtt = stat(rtt)

  // 按键 → WSL → 回显 → 画出来；用 cat 避开提示符插件的重绘
  term.input('cat > /dev/null\r')
  await sleep(500)
  const parsed: number[] = [], drawn: number[] = []
  for (let i = 0; i < 100; i++) {
    const p = Promise.withResolvers<void>(), r = Promise.withResolvers<void>()
    const a = term.onWriteParsed(() => p.resolve()), b = term.onRender(() => r.resolve())
    const t = performance.now()
    term.input('x')
    await p.promise
    parsed.push(performance.now() - t)
    await r.promise
    drawn.push(performance.now() - t)
    a.dispose(); b.dispose()
    await sleep(20 + Math.random() * 17)
  }
  out.echoParsed = stat(parsed)
  out.echoDrawn = stat(drawn)
  term.input('\x03')
  await sleep(300)

  let frames = 0, worst = 0, last = performance.now(), counting = true
  const tick = (n: number) => { frames++; worst = Math.max(worst, n - last); last = n; if (counting) requestAnimationFrame(tick) }
  requestAnimationFrame(tick)
  const t = performance.now()
  term.input("seq 1 300000; echo DO''NE\r")
  await until('大量输出结束', () => /^DONE$/m.test(text(s).slice(-400)), 30000)
  const ms = performance.now() - t
  counting = false
  out.flood = { bytes: 1988895, ms: Math.round(ms), fps: Math.round((frames * 1000) / ms), worstFrameMs: Math.round(worst) }

  term.input('clear; printf "中文宽度|\\n12345678|\\n"\r')
  await sleep(500)
  const lines = text(s).split('\n')
  const cell = (l: string) => { const y = lines.indexOf(l); const b = term.buffer.active.getLine(y); for (let x = 0; b && x < term.cols; x++) if (b.getCell(x)?.getChars() === '|') return x; return -1 }
  out.cjkWidthOk = cell('中文宽度|') === 8 && cell('12345678|') === 8
}

/** 杀掉自己的 bridge，点「重新连接」后标签应该在原目录重开、能用 */
async function reconnectTest(bridge: Bridge, sessions: Sessions, s: Session) {
  const { pid } = await bridge.call<{ pid: number }>('hello')
  const bar = document.getElementById('offline')!
  s.view.term.input(`kill -9 ${pid}\r`)
  await until('断开提示', () => !bar.hidden)
  bar.querySelector('button')!.click()
  await until('重新连上', () => bar.hidden && sessions.list.length === 1 && sessions.list[0] !== s)
  const again = sessions.list[0]!
  if (again.cwd !== s.cwd) throw new Error(`重开的目录不对：${again.cwd}`)
  await until('新终端的提示符', () => text(again).trim() !== '')
  again.view.term.input('expr 40 + 2\r')
  await until('新终端能用', () => /^42$/m.test(text(again)))
}
