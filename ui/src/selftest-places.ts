// 自测连服务器：像用户那样添加一台，指纹、密码错、装 deck、打开窗口都走一遍；再到打开的窗口里看终端、断线重连和标记
import type { Bridge } from './bridge'
import { dialog, sleep, text, until } from './selftest'
import type { Sessions } from './sessions'

const $ = <T extends HTMLElement>(css: string) => document.querySelector<T>(css)!
const all = (css: string) => [...document.querySelectorAll<HTMLElement>(css)]
function check(what: string, ok: boolean) { if (!ok) throw new Error(what) }
const press = (name: string) => all('dialog.server button').find((b) => b.textContent === name)!.click()
const PASSWORD = '.login > .way:not([hidden]) > input'
const title = () => $('dialog.server h2')?.textContent ?? ''
const error = () => $('dialog.server .error')?.textContent ?? ''
const type = (name: string, value: string) => {
  const input = all('dialog.server label').find((l) => l.firstElementChild!.textContent === name)!.querySelector('input')!
  input.value = value
  input.dispatchEvent(new Event('change'))
}

export async function placesTest(bridge: Bridge, out: Record<string, unknown>) {
  const { port } = await bridge.call<{ port: string }>('test:server')
  await until('左下角的条', () => $('.where .tag')?.textContent === 'WSL')
  $('.where').click()
  await until('列表', () => !!$('.places'))
  $('.add-server').click()
  await until('连接窗口', () => !!$('dialog.server[open]'))
  check('列表没收起', !$('.places'))
  await until('找完密钥', () => all('.keys button').length > 0)
  out.keysFound = all('.key-file').length

  // 整串贴进来，拆到各格
  type('地址', `ssh -p ${port} me@127.0.0.1`)
  type('名字', '测试机')
  const values = all('.pair input').map((i) => (i as HTMLInputElement).value)
  check(`地址没拆对：${values}`, values.join() === ['127.0.0.1', port, 'me', '测试机'].join())
  press('密码')
  await until('密码框', () => !!$(PASSWORD)?.offsetParent)
  $<HTMLInputElement>(PASSWORD).value = '错的'
  press('连接')
  await until('先确认指纹', () => title() === '第一次连这台服务器')
  check('没显示指纹', /^SHA256:.{43}$/.test($('.print').textContent!))
  press('信任并连接')
  await until('说密码不对', () => error().includes('密码不对'))
  check('填过的没留着', $<HTMLInputElement>('.pair input').value === '127.0.0.1')

  $<HTMLInputElement>(PASSWORD).value = '密码 1'
  const began = performance.now(), steps: string[] = []
  bridge.on('place-step', ({ step }) => steps.push(step))
  press('连接')
  await until('连上后窗口收起', () => !$('dialog.server'), 20000)
  out.addMs = Math.round(performance.now() - began)
  check(`步骤不对：${steps}`, steps.join() === 'login,check,install,open')

  // 打开的那个窗口自己测完，结果拿过来
  let far = ''
  for (let i = 0; i < 90 && !far; i++) { await sleep(500); far = await bridge.call<string>('test:far') }
  check('服务器的窗口没有结果', !!far)
  out.remote = JSON.parse(far)
  check('服务器的窗口没通过', !(out.remote as { error?: string }).error)
  $('.where').click()
  await until('列表里有它', () => all('.place').length === 2)
  const row = all('.place')[1]!
  check(`列表里写得不对：${row.innerText}`, row.innerText.includes('测试机') && row.innerText.includes(`me@127.0.0.1:${port}`) && row.innerText.includes('SSH'))

  // 编辑到一半取消，什么都没变；移除
  row.querySelector<HTMLElement>('[aria-label^=编辑]')!.click()
  await until('编辑窗口', () => title() === '编辑服务器')
  type('名字', '改过的')
  press('取消')
  await until('窗口收起', () => !$('dialog.server'))
  $('.where').click()
  await until('列表又打开', () => all('.place').length === 2)
  check('取消了却改了', all('.place')[1]!.innerText.includes('测试机'))
  all('.place')[1]!.querySelector<HTMLElement>('[aria-label^=移除]')!.click()
  await until('问一句', () => dialog.title.includes('移除服务器「测试机」'))
  dialog.press('移除')
  await sleep(300)
  $('.where').click()
  await until('移除了', () => all('.place').length === 1)
  $('.add-server').click() // 留着给截图看
  await until('连接窗口', () => all('.keys button').length > 0)
}

export async function remoteTest(bridge: Bridge, sessions: Sessions, out: Record<string, unknown>, add: (path: string) => Promise<void>) {
  out.pid = (await bridge.call<{ pid: number }>('test:server')).pid
  await until('标着 SSH', () => $('.where .tag.ssh')?.textContent === 'SSH' && !$('.where').classList.contains('off'))
  check('名字不对', $('.where .name').textContent === '测试机' && String(document.title) === 'Deck — 测试机')
  await add('~/项目')
  await until('终端', () => !!sessions.active)
  const s = sessions.active!, run = (line: string) => s.view.term.input(`${line}\r`)
  await until('提示符', () => text(s).trim() !== '')
  run('expr 40 + 2; echo "家 $HOME"')
  await until('终端能用', () => /^42$/m.test(text(s)) && /^家 \/tmp\/deck-web-places\/home$/m.test(text(s)))

  // 断线：说一声，自己连回来，终端还是那个，断着时的输出补上
  const bar = document.getElementById('offline')!
  run('(sleep 1; echo 断着时也在跑) & kill -USR1 $SSHTEST_PID')
  await until('断线说明', () => !bar.hidden)
  const cut = performance.now()
  await until('断线时标记变暗', () => $('.where').classList.contains('off'))
  out.offline = bar.querySelector('span')!.textContent
  await until('自己连回来', () => !!bar.hidden, 10000)
  out.backMs = Math.round(performance.now() - cut)
  await until('补上输出', () => /断着时也在跑$/m.test(text(s)))
  check('换了终端', sessions.list.length === 1 && sessions.active === s)
  run('clear; uname -sr; pwd')
  await sleep(600)
}
