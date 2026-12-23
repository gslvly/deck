// 自测文件预览：打开各种文件、编辑、保存、外部改过、离开前确认。文件由 scripts/verify.sh 备好
import { EditorView } from '@codemirror/view'
import type { Bridge } from './bridge'
import { colorOf } from './highlight/theme'
import { sleep, text, until } from './selftest'
import type { Sessions } from './sessions'

const ROOT = '/tmp/deck-web-preview'

const $ = <T extends HTMLElement>(sel: string) => document.querySelector<T>(sel)!
const row = (path: string) => [...document.querySelectorAll<HTMLElement>('.row')].find((r) => r.title === path)

/** 预览里能看到、能点的东西，两部分自测共用 */
export const pane = {
  get el() { return $('.preview') },
  get editor() { const el = $('.preview .cm-editor'); return el ? EditorView.findFromDOM(el) : null },
  get value() { return this.editor?.state.doc.toString() ?? '' },
  /** 看得见的行号，第一项是占位用的 */
  get numbers() { return [...document.querySelectorAll<HTMLElement>('.cm-lineNumbers .cm-gutterElement')].filter((x) => x.style.visibility !== 'hidden').map((x) => x.textContent) },
  /** 某个词是什么颜色，没染色是空的 */
  color(word: string) { return [...document.querySelectorAll<HTMLElement>('.cm-line span')].find((x) => x.textContent === word)?.style.color ?? '' },
  /** 某个词是不是这一类的颜色 */
  isColored(word: string, category: string) {
    const want = document.createElement('i')
    want.style.color = colorOf(category)
    return this.color(word) === want.style.color
  },
  get title() { return $('.preview .name').textContent },
  get notice() { const n = $('.preview .notice'); return n.hidden ? '' : n.firstElementChild!.textContent! },
  get dirty() { return !$('.preview .save').hidden },
  button(name: string) { return [...document.querySelectorAll<HTMLButtonElement>('.preview button')].find((b) => b.offsetParent && b.textContent === name) },
  key(key: string, args: KeyboardEventInit = {}) {
    (document.activeElement ?? document.body).dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...args }))
  },
  save() { this.key('s', { ctrlKey: true, code: 'KeyS' }) },
  select(from: number, to = from) {
    this.editor!.focus()
    this.editor!.dispatch({ selection: { anchor: from, head: to } })
  },
  /** 和用户一样在光标处打字 */
  type(s: string, from: number, to = from) {
    this.select(from, to)
    if (s) this.editor!.dispatch(this.editor!.state.replaceSelection(s), { userEvent: 'input.type' })
  },
}
export async function openFile(path: string) {
  await until(`列出 ${path}`, () => !!row(path))
  row(path)!.click()
}

const undo = () => pane.key('z', { ctrlKey: true, code: 'KeyZ' })

/** 染色、VS Code 的键位、查找、格式化 */
async function editorTest(open: (name: string) => Promise<void>, check: (what: string, ok: boolean) => void) {
  await open('a.js')
  await until('return 是流程关键字色', () => pane.isColored('return', 'flow'))
  pane.select(25)
  pane.key('/', { ctrlKey: true, code: 'Slash' })
  check('注释快捷键', pane.value.includes('\n  // return a + b\n'))
  await until('注释色', () => pane.isColored('// return a + b', 'comment'))
  pane.key('/', { ctrlKey: true, code: 'Slash' })
  check('没有解除注释', !pane.dirty)
  pane.key('ArrowDown', { altKey: true, shiftKey: true })
  check('没有向下复制一行', pane.value.split('return a + b').length === 3)
  undo()
  pane.key('f', { ctrlKey: true, code: 'KeyF' })
  await until('查找框', () => !!$('.cm-search input'))
  check('查找框没翻译', $<HTMLInputElement>('.cm-search input').placeholder === '查找')
  pane.key('Escape')
  check('Esc 应该只关查找框', !$('.cm-search') && !!pane.el.offsetParent)

  // 没有项目配置：用自带的；格式化算一次修改，能撤销
  pane.key('F', { altKey: true, shiftKey: true, code: 'KeyF' })
  await until('格式化', () => pane.value === 'function add(a, b) {\n  return a + b;\n}\n')
  undo()
  check('格式化撤销不了', !pane.dirty)
  pane.type('{', 0)
  pane.button('格式化')!.click()
  await until('语法错误的提示', () => /^没有格式化：/.test(pane.notice))
  undo()
  await open('main.go')
  pane.button('格式化')!.click()
  await until('gofmt', () => pane.value === 'package a\n\nfunc f() {}\n')
  undo()
  await open('crlf.txt')
  check('不能格式化的不该有按钮', !pane.button('格式化'))
  // 几万行的文件跳到最后：前面的一点点过，颜色迟早要到
  await open('long.ts')
  pane.key('End', { ctrlKey: true })
  await until('跳到最后，数字也是数字色', () => pane.isColored('30000', 'number'))
  await open('App.vue')
  await until('Vue 的颜色', () => !!pane.color('const') && !!pane.color('template') && !!pane.color('red'))
  for (const [line, commented] of [['const a: number = 1', '// const a: number = 1'], ['  <div :title="a">{{ a }}</div>', '  <!-- <div :title="a">{{ a }}</div> -->'], ['p { color: red }', '/* p { color: red } */']]) {
    pane.select(pane.value.indexOf(line!) + 4)
    pane.key('/', { ctrlKey: true, code: 'Slash' })
    check(`Vue 里没注释成 ${commented}`, pane.value.includes(`\n${commented}\n`))
    undo()
  }
  await pairsTest(open, check)
  await samplesTest()
}

/** 每种语言的样例都打开看一眼，包里少了哪个语法都会在这里发现 */
async function samplesTest() {
  const dir = `${ROOT}/samples`
  await openFile(dir)
  await until('列出样例', () => !!row(`${dir}/task-list.tsx`))
  for (const path of [...document.querySelectorAll<HTMLElement>('.row')].map((r) => r.title).filter((t) => t.startsWith(`${dir}/`) && !t.endsWith('.svg'))) { // svg 当图片显示
    await openFile(path)
    const name = path.slice(dir.length + 1)
    if (name.endsWith('.md')) { await until('渲染', () => pane.title === name && !!pane.button('编辑')); pane.button('编辑')!.click() }
    await until(`${name} 的颜色`, () => pane.title === name && new Set([...document.querySelectorAll<HTMLElement>('.cm-line span')].map((x) => x.style.color).filter(Boolean)).size >= 2)
  }
  await openFile(dir)
}

/** 括号配对不被字符串和注释里的骗；回车、补括号马上有 */
async function pairsTest(open: (name: string) => Promise<void>, check: (what: string, ok: boolean) => void) {
  await open('pairs.ts')
  const matched = () => [...document.querySelectorAll('.cm-matchingBracket')].map((x) => pane.editor!.posAtDOM(x)).join()
  const at = (s: string) => pane.value.indexOf(s)
  for (const [what, open, close] of [['中括号', at('['), at(']')], ['大括号', at('{'), pane.value.lastIndexOf('}')]] as const) {
    pane.select(open + 1)
    await until(`${what}的框`, () => matched() === `${open},${close}`)
    pane.key('|', { ctrlKey: true, shiftKey: true, code: 'Backslash', keyCode: 220 })
    check(`没跳到配对的${what}`, pane.editor!.state.selection.main.head === close)
  }
  pane.select(at('"}"') + 2)
  await until('字符串里的括号不配对', () => !matched())
  const end = pane.value.length
  pane.type('if (a) ', end)
  // 补括号在真正的输入里做，这里直接走同一个入口
  const type = (s: string) => {
    const view = pane.editor!, { from, to } = view.state.selection.main
    const insert = () => view.state.update(view.state.replaceSelection(s), { userEvent: 'input.type' })
    if (!view.state.facet(EditorView.inputHandler).some((f) => f(view, from, to, s, insert))) view.dispatch(insert())
  }
  type('{')
  pane.key('Enter')
  check('大括号里回车没缩进', pane.value.endsWith('if (a) {\n  \n}'))
  type('"')
  type('"')
  check('引号没补成一对', pane.value.endsWith('\n  ""\n}'))
  pane.key('Enter')
  type('}')
  check('打闭括号没退回', pane.value.endsWith('\n  ""\n}\n}'))
  while (pane.dirty) undo()
  // 一句没写完就换行，多缩一层；写完再换行，退回来
  pane.select(end)
  type('const a =')
  pane.key('Enter')
  check('没写完的一句，下一行没缩进', pane.value.endsWith('const a =\n  '))
  type('1')
  pane.key('Enter')
  check('写完了没退回', pane.value.endsWith('const a =\n  1\n'))
  while (pane.dirty) undo()
}

export async function previewTest(bridge: Bridge, sessions: Sessions, out: Record<string, unknown>) {
  const disk = async (name: string) => (await bridge.call<{ text?: string }>('read', { path: `${ROOT}/${name}` })).text ?? ''
  const check = (what: string, ok: boolean) => { if (!ok) throw new Error(`${what}；标题 ${pane.title}，提示「${pane.notice}」，内容 ${JSON.stringify(pane.value.slice(0, 80))}`) }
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
  check('内容不对', pane.value === 'function add(a, b) {\n  return a + b\n}\n')
  await until('行号', () => pane.numbers.join() === '1,2,3,4')
  check('抢了终端的焦点', s.view.el.contains(document.activeElement))
  await until('终端变窄', () => s.view.term.cols < cols)

  // 不能编辑的
  await open('gbk.txt')
  check('GBK 应该只读', pane.editor!.state.readOnly && /UTF-8/.test(pane.notice) && !pane.button('保存'))
  await open('big.txt')
  check('大文件应该只读', pane.editor!.state.readOnly && /只显示开头/.test(pane.notice))
  await open('data.bin')
  check('二进制没说明', /二进制文件，3 字节/.test($('.preview .message').textContent!))
  await open('icon.png')
  const img = $<HTMLImageElement>('.preview img')
  await until('图片', () => img.naturalWidth > 0)

  // 编辑：缩进、撤销、保存；混着用的换行原样留着
  await open('a.js')
  pane.type('', 35)
  pane.key('Enter')
  check('回车没跟着缩进', pane.value.startsWith('function add(a, b) {\n  return a + b\n  \n') && pane.dirty)
  pane.key('Tab')
  check('Tab 没缩进', pane.value.includes('\n    \n'))
  undo()
  undo()
  check('撤销后应该算没改过', !pane.dirty)
  pane.select(0, 25)
  pane.key('Tab')
  check('没有整体缩进', pane.value.startsWith('  function add(a, b) {\n    return'))
  pane.key('Tab', { shiftKey: true })
  check('没有退回缩进', !pane.dirty)
  await editorTest(open, check)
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
  await new Promise(requestAnimationFrame) // 编辑框要到下一帧才量出真正的行高，量之前滚会滚错地方
  pane.editor!.scrollDOM.scrollTop = 4000
  run(`echo 501 >> ${ROOT}/long.txt`)
  await until('跟着磁盘更新', () => pane.value.endsWith('\n501\n'))
  await until('行号跟着滚动', () => pane.numbers.includes('201') && !pane.numbers.includes('150'))
  check('滚动位置变了', pane.editor!.scrollDOM.scrollTop === 4000)

  // 改过就提示冲突，不动用户的内容
  pane.type('我的\n', 0)
  run(`echo 502 >> ${ROOT}/long.txt`)
  await until('冲突提示', () => /冲突/.test(pane.notice))
  pane.save()
  await sleep(500)
  check('冲突时不该写', pane.value.startsWith('我的\n1\n') && (await disk('long.txt')).startsWith('1\n'))
  pane.button('用我的覆盖')!.click()
  await until('覆盖', () => !pane.dirty && !pane.notice)
  check('没覆盖', (await disk('long.txt')).startsWith('我的\n1\n') && !(await disk('long.txt')).includes('502'))
  pane.type('又改\n', 0)
  run(`echo 外部 > ${ROOT}/long.txt`)
  await until('又冲突', () => /冲突/.test(pane.notice))
  pane.button('载入磁盘上的')!.click()
  await until('载入', () => pane.value === '外部\n' && !pane.dirty && !pane.notice)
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
  await until('存完换过去', () => pane.title === 'a.js' && !!pane.editor)
  check('离开时没存', await disk('long.txt') === '乙甲外部\n')
  pane.type('丢掉', 0)
  await openFile(`${ROOT}/long.txt`)
  await until('点第一个时问', () => !!pane.button('不保存'))
  await openFile(`${ROOT}/empty.txt`) // 又改主意点了另一个，以后点的为准
  await sleep(50)
  pane.button('不保存')!.click()
  await until('去后点的那个', () => pane.title === 'empty.txt' && !!pane.editor)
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
  check('焦点被抢走了', document.activeElement === pane.editor!.contentDOM)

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
  pane.editor!.focus()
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
