// 自测页面到外壳的线：故意弄坏请求，打的字、输出、新终端都不能漏、不能重，也不用重启
import type { Bridge } from './bridge'
import { sleep, text, until } from './selftest'
import type { Session, Sessions } from './sessions'

/** 坏一次的几种坏法。发：发不出去；发了没听到：外壳收到了，回应丢了；没回应：一直挂着；丢输出：取回来的一批丢了；取不到：取数据的请求一直挂着 */
type Fault = '发' | '发了没听到' | '没回应' | '丢输出' | '取不到'

const real = window.fetch.bind(window)
const failed = () => new TypeError('Failed to fetch')
const hang = (signal?: AbortSignal | null) => new Promise<never>((_, no) => signal?.addEventListener('abort', () => no(failed())))

/** 坏一次就恢复，返回坏过没有 */
function breakOnce(fault: Fault) {
  const poll = fault === '丢输出' || fault === '取不到'
  let hit = false
  window.fetch = async (url, o) => {
    const mine = String(url).endsWith(poll ? '/wails/stream/poll' : '/wails/stream/send')
    if (hit || !mine) return real(url, o)
    if (fault === '丢输出') {
      const got = await real(url, o)
      if (got.status !== 200 || hit) return got
      hit = true
      throw failed()
    }
    hit = true
    if (fault === '没回应' || fault === '取不到') return hang(o?.signal)
    if (fault === '发了没听到') await real(url, o)
    throw failed()
  }
  return () => hit
}

export async function wireTest(bridge: Bridge, sessions: Sessions, s: Session, out: Record<string, unknown>) {
  const count = (x: Session, re: RegExp) => text(x).match(re)?.length ?? 0
  const took: Record<string, number> = {}
  for (const [i, fault] of (['发', '发了没听到', '丢输出', '没回应', '取不到'] as const).entries()) {
    const before = bridge.tries, hit = breakOnce(fault), t = performance.now()
    s.view.term.input(`clear; seq -f 'L%g' 1 500; echo E''ND${i}\r`)
    await until(`弄坏「${fault}」`, () => hit(), 30_000)
    if (fault === '取不到') s.view.term.input(`echo la''ter\r`)
    await until(`「${fault}」以后输出到齐`, () => count(s, new RegExp(`^END${i}$`, 'gm')) > 0)
    await until(`「${fault}」以后重连`, () => bridge.tries > before)
    took[fault] = Math.round(performance.now() - t)
    await sleep(300)
    const lines = text(s).match(/^L\d+$/gm) ?? []
    if (lines.length !== 500 || lines.some((l, n) => l !== `L${n + 1}`)) throw new Error(`「${fault}」以后输出漏了或重了：${lines.length} 行`)
    if (count(s, new RegExp(`^END${i}$`, 'gm')) !== 1) throw new Error(`「${fault}」以后命令运行了不止一次`)
  }
  out.recoverMs = took

  // 卡住时开新终端，不用重启也能开出来
  breakOnce('没回应')
  const had = sessions.list.length
  void sessions.openHere()
  await until('卡住时开的新终端', () => sessions.list.length === had + 1)

  // 断得久：说一声正在重连，这时打的字接上后补发
  const bar = document.getElementById('offline')!
  sessions.activate(s)
  window.fetch = async (url, o) => { if (String(url).includes('/wails/stream/')) throw failed(); return real(url, o) }
  s.view.term.input("echo ty''ped\r")
  await until('断线提示', () => bar.hidden === false)
  if (!bar.querySelector('button')!.hidden) throw new Error('自动重连时不该有「重新连接」按钮')
  await sleep(500)
  window.fetch = real
  await until('重新接上', () => bar.hidden === true)
  await until('补发打的字', () => count(s, /^typed$/gm) === 1)
  if (sessions.list.length !== had + 1) throw new Error('重连以后终端的数目变了')

  // 提示长什么样：断着时发不了截图的请求，所以先请它截，再断开
  const shot = bridge.call('test:shot', { arg: 'down' })
  await sleep(50)
  bridge.down = true
  bridge.onDown()
  await shot
  bridge.down = false
  bridge.onDown()
}
