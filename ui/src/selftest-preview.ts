// 自测文件预览：打开各种文件、编辑、保存、外部改过、离开前确认。文件由 scripts/verify.sh 备好
import type { Bridge } from './bridge'
import { sleep, text, until } from './selftest'
import type { Sessions } from './sessions'

const ROOT = '/tmp/deck-web-preview'

const $ = <T extends HTMLElement>(sel: string) => document.querySelector<T>(sel)!
const row = (path: string) => [...document.querySelectorAll<HTMLElement>('.row')].find((r) => r.title === path)

/** 预览里能看到、能点的东西，两部分自测共用 */
export const pane = {
  get el() { return $('.preview') },
  get area() { return $<HTMLTextAreaElement>('.preview textarea') },
  get title() { return $('.preview .name').textContent },
  get notice() { const n = $('.preview .notice'); return n.hidden ? '' : n.firstElementChild!.textContent! },
  get dirty() { return !$('.preview .unsaved').hidden },
  button(name: string) { return [...document.querySelectorAll<HTMLButtonElement>('.preview button')].find((b) => b.offsetParent && b.textContent === name) },
  key(key: string, args: KeyboardEventInit = {}) {
    (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...args }))
  },
  save() { this.key('s', { ctrlKey: true, code: 'KeyS' }) },
  /** 和用户一样在光标处打字 */
  type(s: string, from: number, to = from) {
    this.area.focus()
    this.area.setSelectionRange(from, to)
    document.execCommand('insertText', false, s)
  },
}
export async function openFile(path: string) {
  await until(`列出 ${path}`, () => !!row(path))
  row(path)!.click()
}

export async function previewTest(bridge: Bridge, sessions: Sessions, out: Record<string, unknown>) {
  const disk = async (name: string) => (await bridge.call<{ text?: string }>('read', { path: `${ROOT}/${name}` })).text ?? ''
  const check = (what: string, ok: boolean) => { if (!ok) throw new Error(`${what}；标题 ${pane.title}，提示「${pane.notice}」，内容 ${JSON.stringify(pane.area?.value.slice(0, 80))}`) }
  const open = async (name: string) => {
    await openFile(`${ROOT}/${name}`)
    await until(`打开 ${name}`, () => pane.title === name && !!$('.preview .content').firstChild)
  }
  await until('终端', () => !!sessions.active)
  const s = sessions.active!
  await until('提示符', () => text(s).trim() !== '')
  await sleep(1000)
  const run = (cmd: string) => s.view.term.input(` ${cmd}\r`)
  const { cols } = s.view.term

  // 打开：焦点留在终端，终端让出地方
  check('一开始不该有预览', !pane.el.offsetParent)
  await open('a.js')
  check('内容不对', pane.area.value === 'function add(a, b) {\n  return a + b\n}\n')
  await until('行号', () => $('.gutter').textContent === '1\n2\n3\n4')
  check('抢了终端的焦点', s.view.el.contains(document.activeElement))
  await until('终端变窄', () => s.view.term.cols < cols)

  // 不能编辑的
  await open('gbk.txt')
  check('GBK 应该只读', pane.area.readOnly && /UTF-8/.test(pane.notice) && !pane.button('保存'))
  await open('big.txt')
  check('大文件应该只读', pane.area.readOnly && /只显示开头/.test(pane.notice))
  await open('data.bin')
  check('二进制没说明', /二进制文件，3 字节/.test($('.preview .message').textContent!))
  await open('icon.png')
  const img = $<HTMLImageElement>('.preview img')
  await until('图片', () => img.naturalWidth > 0)

  // 编辑：缩进、撤销、保存；混着用的换行原样留着
  await open('a.js')
  pane.type('', 35)
  pane.key('Enter')
  check('回车没跟着缩进', pane.area.value.startsWith('function add(a, b) {\n  return a + b\n  \n') && pane.dirty)
  pane.key('Tab')
  check('Tab 没缩进', pane.area.value.includes('\n    \n'))
  document.execCommand('undo')
  document.execCommand('undo')
  check('撤销后应该算没改过', !pane.dirty)
  pane.area.setSelectionRange(0, 25)
  pane.key('Tab')
  check('没有整体缩进', pane.area.value.startsWith('  function add(a, b) {\n    return'))
  pane.key('Tab', { shiftKey: true })
  check('没有退回缩进', !pane.dirty)
  await open('empty.txt')
  pane.type('有内容了', 0)
  pane.save()
  await until('空文件存好', () => !pane.dirty)
  check('空文件没写进去', await disk('empty.txt') === '有内容了')
  await open('crlf.txt')
  pane.type('改过的', 4, 7)
  const t = performance.now()
  pane.save()
  await until('保存', () => !pane.dirty)
  out.saveMs = Math.round(performance.now() - t)
  check('换行被改了', await disk('crlf.txt') === '第一行\r\n改过的\n第三行\r\n')
  await sleep(600)
  check('把自己存的当成了别处改的', !pane.notice && !pane.dirty)

  // 别处改了：没改过就跟着换，滚动位置不动
  await open('long.txt')
  pane.area.scrollTop = 4000
  run(`echo 501 >> ${ROOT}/long.txt`)
  await until('跟着磁盘更新', () => pane.area.value.endsWith('\n501\n'))
  await until('行号跟着滚动', () => $('.gutter').textContent!.startsWith('201\n'))
  check('滚动位置变了', pane.area.scrollTop === 4000)

  // 改过就提示冲突，不动用户的内容
  pane.type('我的\n', 0)
  run(`echo 502 >> ${ROOT}/long.txt`)
  await until('冲突提示', () => /冲突/.test(pane.notice))
  pane.save()
  await sleep(500)
  check('冲突时不该写', pane.area.value.startsWith('我的\n1\n') && (await disk('long.txt')).startsWith('1\n'))
  pane.button('用我的覆盖')!.click()
  await until('覆盖', () => !pane.dirty && !pane.notice)
  check('没覆盖', (await disk('long.txt')).startsWith('我的\n1\n') && !(await disk('long.txt')).includes('502'))
  pane.type('又改\n', 0)
  run(`echo 外部 > ${ROOT}/long.txt`)
  await until('又冲突', () => /冲突/.test(pane.notice))
  pane.button('载入磁盘上的')!.click()
  await until('载入', () => pane.area.value === '外部\n' && !pane.dirty && !pane.notice)
  run(`rm ${ROOT}/long.txt`)
  await until('删除提示', () => /删除/.test(pane.notice))
  pane.button('重新创建')!.click()
  await until('重新创建', () => !pane.notice)
  check('没有重新创建', await disk('long.txt') === '外部\n')

  // 没保存就离开
  pane.type('甲', 0)
  await openFile(`${ROOT}/a.js`)
  await until('离开前问', () => /还没保存/.test(pane.notice))
  pane.button('取消')!.click()
  check('取消后应该留下', pane.title === 'long.txt' && pane.dirty && !pane.notice)
  pane.key('Escape')
  await until('Esc 也问', () => /还没保存/.test(pane.notice))
  pane.type('乙', 0)
  check('接着打字就是不走了', !pane.notice && pane.dirty)
  await openFile(`${ROOT}/a.js`)
  await until('再问', () => !!pane.button('不保存'))
  $('.notice button').click() // 保存
  await until('存完换过去', () => pane.title === 'a.js' && !!pane.area)
  check('离开时没存', await disk('long.txt') === '乙甲外部\n')
  pane.type('丢掉', 0)
  await openFile(`${ROOT}/long.txt`)
  await until('点第一个时问', () => !!pane.button('不保存'))
  await openFile(`${ROOT}/empty.txt`) // 又改主意点了另一个，以后点的为准
  await sleep(50)
  pane.button('不保存')!.click()
  await until('去后点的那个', () => pane.title === 'empty.txt' && !!pane.area)
  await open('a.js')
  pane.type('丢掉', 0)
  pane.key('Escape')
  await until('关之前问', () => !!pane.button('不保存'))
  pane.button('不保存')!.click()
  check('没关掉', !pane.el.offsetParent && s.view.el.contains(document.activeElement))
  check('不保存却写了', (await disk('a.js')).startsWith('function'))
  await until('终端恢复宽度', () => s.view.term.cols === cols)

  // 正在改文件时终端自己退出，焦点不能跑到别的终端里
  await sessions.openIn(ROOT, ROOT)
  await until('第二个提示符', () => text(sessions.active!).trim() !== '')
  await open('a.js')
  pane.type('// 说明\n', 0)
  sessions.active!.view.term.input(' exit\r')
  await until('终端退出', () => sessions.list.length === 1)
  check('焦点被抢走了', document.activeElement === pane.area)

  // 断线：说清楚没存上；重连后能接着存
  const { pid } = await bridge.call<{ pid: number }>('hello')
  const offline = document.getElementById('offline')!
  sessions.active!.view.term.input(` kill -9 ${pid}\r`)
  await until('断开', () => !offline.hidden)
  pane.save()
  await until('没存上的提示', () => /没有保存：WSL 连接已断开/.test(pane.notice))
  check('断线后修改没了', pane.dirty)
  offline.querySelector('button')!.click()
  await until('重新连上', () => offline.hidden && !!sessions.active)
  pane.area.focus()
  pane.save()
  await until('重连后能存', () => !pane.dirty && !pane.notice)
  check('重连后没写进去', (await disk('a.js')).startsWith('// 说明\nfunction'))

  // 拖宽，再留一个冲突给截图看
  const handle = $('.preview .handle'), before = pane.el.offsetWidth, x = handle.getBoundingClientRect().x + 3
  handle.setPointerCapture = () => {} // 冒充的指针抓不住
  const drag = (type: string, clientX: number) => handle.dispatchEvent(new PointerEvent(type, { clientX }))
  drag('pointerdown', x)
  drag('pointermove', x - 60)
  drag('lostpointercapture', x - 60)
  check(`没拖宽：${before} → ${pane.el.offsetWidth}`, Math.abs(pane.el.offsetWidth - before - 60) <= 2)
  pane.type('我的修改\n', 0)
  await until('新终端能用', () => text(sessions.active!).trim() !== '')
  await sleep(800)
  sessions.active!.view.term.input(` echo '// AI' >> ${ROOT}/a.js\r`)
  await until('最后的冲突', () => /冲突/.test(pane.notice))
}
