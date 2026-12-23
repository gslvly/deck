// 在真的 WebView2 里量染色：开一个不抢焦点的窗口（和 Deck 一样用 Wails 提供打包后的页面），量完关掉、清干净。
// 要在 WSL 里跑，网络是镜像模式。用法：node tools/bench.mts [截图存到哪个目录] [只截图不测量，只截名字对得上的样例]
import { execFileSync, spawn } from 'node:child_process'
import { cpSync, existsSync, mkdirSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { colorOf } from '../src/highlight/theme.ts'
import { Cdp } from './cdp.mts'

const PORT = 9377, shots = process.argv[2]
const ui = fileURLToPath(new URL('..', import.meta.url)), shell = join(ui, 'bench/shell')
const sleep = (ms: number) => new Promise((done) => setTimeout(done, ms))
const round = (n: number) => Math.round(n * 10) / 10
const say = (name: string, value: unknown) => console.log(name.padEnd(28), typeof value === 'string' ? value : JSON.stringify(value))
const rgb = (category: string) => `rgb(${colorOf(category).slice(1).match(/../g)!.map((p) => parseInt(p, 16)).join(', ')})`
let failed = 0
const check = (name: string, ok: boolean, detail: unknown = '') => { if (!ok) failed++; say(`${ok ? '过' : '没过'}  ${name}`, detail) }

rmSync(join(shell, 'dist/assets'), { recursive: true, force: true })
execFileSync('npx', ['vite', 'build', '--config', 'bench/vite.config.ts', '--logLevel', 'warn'], { cwd: ui, stdio: 'inherit' })
const temp = execFileSync('cmd.exe', ['/c', 'echo %TEMP%'], { cwd: '/mnt/c', encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).trim()
const dir = join(execFileSync('wslpath', ['-u', temp], { encoding: 'utf8' }).trim(), `deck-web-highlight-bench-${process.pid}`)
mkdirSync(dir)
execFileSync('go', ['build', '-o', join(ui, '../bin/highlight-bench.exe'), './ui/bench/shell'], { cwd: join(ui, '..'), stdio: 'inherit', env: { ...process.env, GOOS: 'windows', CGO_ENABLED: '0' } })
cpSync(join(ui, '../bin/highlight-bench.exe'), join(dir, 'shell.exe'))
const app = spawn(join(dir, 'shell.exe'), [String(PORT), `${temp}\\deck-web-highlight-bench-${process.pid}\\data`], { cwd: dir, stdio: ['pipe', 'ignore', 'ignore'] })
const stopped = new Promise<never>((_, fail) => { for (const s of ['SIGINT', 'SIGTERM'] as const) process.once(s, () => fail(new Error('中途停了'))) })
try {
  await Promise.race([measure(await Cdp.connect(PORT)), stopped])
} finally {
  app.stdin.end()
  // 浏览器进程晚一点才放开文件
  for (let i = 0; i < 50 && existsSync(dir); i++) { await sleep(200); try { rmSync(dir, { recursive: true, force: true }) } catch { /* 再等等 */ } }
  if (existsSync(dir)) say('没清掉', dir)
}
process.exit(failed ? 1 : 0)

async function measure(cdp: Cdp) {
  const workers = new Set<string>()
  cdp.on('Target.attachedToTarget', (p) => { if (p.targetInfo.type === 'worker') workers.add(p.sessionId) })
  cdp.on('Target.detachedFromTarget', (p) => workers.delete(p.sessionId))
  await cdp.send('Target.setAutoAttach', { autoAttach: true, waitForDebuggerOnStart: false, flatten: true })
  cdp.on('Runtime.consoleAPICalled', (p) => say(`页面 ${p.type}`, p.args.map((a: any) => a.value ?? a.description).join(' ')))
  await cdp.send('Runtime.enable')
  await cdp.send('Emulation.setFocusEmulationEnabled', { enabled: true })
  for (let i = 0; i < 50 && !await cdp.run('!!window.bench'); i++) await sleep(100)
  say('浏览器', await cdp.run('navigator.userAgent.match(/Edg.*|Chrome\\S*/)[0] + "  " + location.href'))
  await sleep(1000)

  if (process.argv[3]) return gallery(cdp)
  for (const name of ['go', 'typescript', 'vue']) {
    console.log(`\n== ${name}`)
    await cdp.run('bench.longTasks.length = 0')
    const first = await cdp.run(`bench.open('${name}')`)
    say('第一次打开', times(first))
    await cdp.run('bench.close()')
    await sleep(300)
    say('再打开', times(await cdp.run(`bench.open('${name}')`)))
    await sleep(800)
    for (const [where, ratio] of [['底部', 1], ['中间', 0.5], ['开头', 0], ['底部', 1]] as const) {
      const t = await cdp.run(`bench.jump(${ratio})`)
      check(`跳到${where}`, t.painted < 100, times(t))
      await sleep(200)
    }
    if (shots) await shot(cdp, name)
    check('打开和跳转没有卡顿', !(await cdp.run('bench.longTasks.length')), await cdp.run('bench.longTasks'))
    for (const [where, ratio] of [['开头', 0.02], ['中间', 0.5], ['末尾', 0.98]] as const) await typing(cdp, where, ratio)
    await cdp.run('bench.close()')
  }

  console.log('\n== 中文输入法')
  await cdp.run("bench.open('typescript')")
  await sleep(800)
  await compose(cdp, '注释里', '// 右侧', 0.5, ['z', 'zh', 'zho', 'zhong', '中文'])
  // 组着字时让别的词换颜色：retur + n 成了关键字；打出 //，后面半行成了注释
  await cdp.run("bench.put('  return', 0.5)")
  await key(cdp, 'Backspace', 8)
  await sleep(200)
  await compose(cdp, '词变成关键字', '', 0, ['n', 'ni', 'n'], rgb('flow'))
  await compose(cdp, '后面半行变成注释', 'if (', 0.5, ['/', '//', '//n', '//你'], rgb('comment'), 1)
  await cdp.run("bench.close()")
  await cdp.run("bench.open('vue-short')")
  await sleep(500)
  if (shots) await shot(cdp, 'vue-short')
  await compose(cdp, 'Vue 模板里', '没有名字', 0, ['m', 'ma', '吗'])
  await cdp.run('bench.close()')

  if (shots) await gallery(cdp)

  console.log('\n== 释放')
  const before = workers.size
  await sleep(11_000)
  check('都关掉后 Worker 结束', before === 1 && workers.size === 0, `${before} → ${workers.size}`)
}

function times(t: Record<string, number>) {
  const names: Record<string, string> = { lines: '行数', created: '建编辑框', inPage: '颜色进页面', painted: '画出来' }
  return Object.entries(t).map(([k, v]) => `${names[k]} ${round(v)}`).join('，')
}

async function key(cdp: Cdp, name: string, code: number, text?: string) {
  await cdp.send('Input.dispatchKeyEvent', { type: 'keyDown', key: name, windowsVirtualKeyCode: code, text })
  await cdp.send('Input.dispatchKeyEvent', { type: 'keyUp', key: name, windowsVirtualKeyCode: code })
}

/** 连续打字，从浏览器的跟踪记录里数每个字让主线程忙了多久（排版、绘制、换颜色都算） */
async function typing(cdp: Cdp, where: string, ratio: number) {
  await cdp.run(`bench.put('\\n', ${ratio})`)
  await sleep(300)
  const before = await cdp.run<number>('bench.text().length'), events: any[] = []
  cdp.on('Tracing.dataCollected', (p) => events.push(...p.value))
  await cdp.send('Tracing.start', { transferMode: 'ReportEvents', traceConfig: { includedCategories: ['toplevel', 'devtools.timeline', 'disabled-by-default-devtools.timeline'] } })
  const typed = 'const added = value + other.call(1) // note '.repeat(3)
  for (const char of typed) {
    await key(cdp, char, /\w/.test(char) ? char.toUpperCase().charCodeAt(0) : 0, char)
    await sleep(30)
  }
  await sleep(300)
  const done = new Promise<void>((r) => cdp.on('Tracing.tracingComplete', () => r()))
  await cdp.send('Tracing.end')
  await done
  const keys = events.filter((e) => e.name === 'EventDispatch' && e.args?.data?.type === 'keydown').sort((a, b) => a.ts - b.ts)
  const tasks = events.filter((e) => e.name === 'RunTask' && e.dur && e.pid === keys[0]?.pid && e.tid === keys[0]?.tid)
  const busy = keys.map((k, i) => {
    const until = keys[i + 1]?.ts ?? k.ts + 100_000
    return tasks.filter((t) => t.ts + t.dur > k.ts && t.ts + t.dur <= until).reduce((sum, t) => sum + t.dur / 1000, 0)
  }).sort((a, b) => a - b)
  const longest = Math.max(...tasks.map((t) => t.dur / 1000))
  const kept = await cdp.run<number>('bench.text().length') - before
  check(`在${where}打 ${typed.length} 个字`, keys.length === typed.length && kept >= typed.length && longest < 50,
    `${keys.length} 次按键，多了 ${kept} 个字，每字主线程 中位 ${round(busy[busy.length >> 1]!)} 最慢 ${round(busy.at(-1)!)} 毫秒，最长一段 ${round(longest)} 毫秒`)
}

/** 组字：每一步等颜色更新完再走下一步，最后上屏。after 空着就在光标处；look 是看旁边哪个字的颜色，负的往前数，正的往后数 */
async function compose(cdp: Cdp, name: string, after: string, ratio: number, steps: string[], finalColor = '', look = -1) {
  const at = !after ? await cdp.run<number>('bench.caret()') : await cdp.run<number>(`bench.put('${after}', ${ratio})`)
  await sleep(200)
  const before = await cdp.run<string>('bench.text()'), colors: string[] = []
  await cdp.run('bench.ime.start = bench.ime.end = 0')
  const paints = await cdp.run<number>('bench.repaints')
  let kept = true
  for (const text of steps) {
    await cdp.send('Input.imeSetComposition', { text, selectionStart: text.length, selectionEnd: text.length })
    await sleep(150)
    kept &&= await cdp.run<boolean>('bench.composing()') && await cdp.run('bench.ime.end') === 0
    kept &&= await cdp.run('bench.text()') === before.slice(0, at) + text + before.slice(at)
    colors.push(await cdp.run(`bench.colorAt(${at + (look < 0 ? look : look + text.length)})`))
  }
  const during = await cdp.run<number>('bench.repaints') - paints, word = steps.at(-1)!
  await cdp.send('Input.insertText', { text: word })
  await sleep(200)
  const right = await cdp.run('bench.text()') === before.slice(0, at) + word + before.slice(at)
  const ime = await cdp.run('bench.ime'), last = await cdp.run<string>(`bench.colorAt(${at + (look < 0 ? look : look + word.length)})`)
  check(name, kept && right && ime.start === 1 && ime.end === 1 && (!finalColor || last === finalColor), `组字没断 ${kept}，字没丢 ${right}，期间换颜色 ${during} 次，旁边的字 ${colors.join(' → ')}，上屏后 ${last}`)
}

/** 每个样例截一张，再截选中、查找、配对括号 */
async function gallery(cdp: Cdp) {
  console.log('\n== 截图')
  const names = readdirSync(join(ui, 'test/samples')).filter((n) => !process.argv[3] || new RegExp(process.argv[3]).test(n))
  for (const name of names) {
    await cdp.run(`bench.open('${name}')`)
    await sleep(150)
    await shot(cdp, name)
    await cdp.run('bench.close()')
  }
  await cdp.run("bench.open('queue.ts')")
  for (const [name, action] of [['状态-选中', "bench.select('  async push(data: T, level = Level.Low): Promise<number> {\\n    const id = this.jobs.length + 1\\n    if (id > LIMIT || !data) throw new Error(`满了')"], ['状态-相同的词', "bench.select('jobs')"], ['状态-配对括号', "bench.put('slice(from, to')"], ['状态-查找', "bench.select('Job'), bench.find('Job')"]] as const) {
    await cdp.run(`void (${action})`)
    await sleep(400)
    await shot(cdp, name)
  }
  await cdp.run('bench.close()')
}

async function shot(cdp: Cdp, name: string) {
  mkdirSync(shots!, { recursive: true })
  const { data } = await cdp.send('Page.captureScreenshot', { format: 'png' })
  writeFileSync(join(shots!, `${name}.png`), Buffer.from(data, 'base64'))
}
