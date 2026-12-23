// 自测 Markdown：渲染、图片、链接、源码来回切，文件里的脚本不能执行。文件由 scripts/verify.sh 备好
import type { Bridge } from './bridge'
import { sleep, text, until } from './selftest'
import { openFile, pane } from './selftest-preview'
import type { Sessions } from './sessions'

const ROOT = '/tmp/deck-web-markdown'

export async function markdownTest(_bridge: Bridge, sessions: Sessions, out: Record<string, unknown>) {
  const view = () => document.querySelector<HTMLElement>('.markdown')!
  // 换文件时有一会儿什么都没有
  const link = (name: string) => [...(view()?.querySelectorAll('a') ?? [])].find((a) => a.textContent === name)!
  const check = (what: string, ok: boolean) => { if (!ok) throw new Error(`${what}；${view()?.innerHTML.slice(0, 600)}`) }
  await until('终端', () => !!sessions.active)
  await until('提示符', () => text(sessions.active!).trim() !== '')
  await sleep(1000)

  await openFile(`${ROOT}/README.md`)
  await until('渲染', () => !!view()?.querySelector('h1'))
  check(`没用上次的宽度：${pane.el.offsetWidth}`, pane.el.offsetWidth === 600)
  const img = view().querySelector('img')!
  await until('本地图片', () => img.naturalWidth > 0)
  check('表格、勾选框、代码块不对', view().querySelectorAll('td').length === 2 && !!view().querySelector('td br')
    && [...view().querySelectorAll('input')].map((i) => i.checked).join() === 'true,false' && !!view().querySelector('pre code'))
  check('注释不该显示', !view().textContent!.includes('注释'))
  await sleep(300)
  check('文件里的脚本执行了', !('hacked' in window) && !view().querySelector('script') && view().querySelectorAll('img').length === 1
    && view().textContent!.includes('<script>') && !link('坏链接'))

  // 链接：打开别的文件并跳到标题，再回来
  link('指南').click()
  await until('打开指南', () => pane.title === 'guide.md' && !!view()?.querySelector('h1'))
  const h2 = view().querySelector('h2')!
  out.anchorTop = Math.round(h2.getBoundingClientRect().top - view().getBoundingClientRect().top)
  check('没跳到标题', view().scrollTop > 500 && h2.getBoundingClientRect().bottom <= innerHeight)
  link('回去').click()
  await until('回到 README', () => pane.title === 'README.md' && !!link('标题'))

  // 切到源码改，切回来看得到，还没保存；存了以后别处再改，渲染跟着变
  pane.button('编辑')!.click()
  pane.type('改过的', 2, 2)
  pane.button('渲染')!.click()
  check('渲染的不是改过的内容', view().querySelector('h1')!.textContent === '改过的示例项目' && pane.dirty)
  view().focus()
  pane.save()
  await until('渲染时也能存', () => !pane.dirty)
  sessions.active!.view.term.input(` sed -i '1s/.*/# 示例项目（已更新）/' ${ROOT}/README.md\r`)
  await until('渲染跟着磁盘变', () => view().querySelector('h1')!.textContent === '示例项目（已更新）')

  await bigFile(out, check)
  await openFile(`${ROOT}/README.md`)
  await until('回到 README', () => pane.title === 'README.md' && !!view()?.querySelector('h1'))
}

/** 接近 10 MB 的：不卡，只有屏幕附近的在页面上，滚到哪、跳到哪都对 */
async function bigFile(out: Record<string, unknown>, check: (what: string, ok: boolean) => void) {
  const view = () => document.querySelector<HTMLElement>('.markdown')!
  const frame = () => new Promise<void>((r) => requestAnimationFrame(() => setTimeout(r)))
  const elements = () => view().querySelectorAll('*').length
  /** 屏幕顶上那一行写的什么 */
  const top = () => {
    const box = view().getBoundingClientRect()
    return document.elementFromPoint(box.left + 60, box.top + 24)?.closest('li, pre, h1, h2, p')?.textContent ?? ''
  }
  /** 屏幕上从头到尾都有内容，没有露出空白 */
  const filled = () => {
    const box = view().getBoundingClientRect(), parts = [...view().querySelectorAll('.part')].map((p) => p.getBoundingClientRect())
    return parts[0]!.top <= box.top + 15 && parts.at(-1)!.bottom >= box.bottom - 31
  }
  let worst = 0
  const watch = new PerformanceObserver((l) => { for (const e of l.getEntries()) worst = Math.max(worst, e.duration) })
  watch.observe({ type: 'longtask' })
  const start = performance.now()
  await openFile(`${ROOT}/big.md`)
  await until('大文件排好', () => pane.title === 'big.md' && !!view()?.querySelector('h1'))
  out.bigOpen = Math.round(performance.now() - start)
  const box = view()

  // 一点点往下滚，看到的要接得上，不能跳
  let last = 0, most = 0
  const slow: number[] = []
  for (let i = 0; i < 60; i++) {
    const t = performance.now()
    box.scrollTop += 300
    await frame()
    slow.push(performance.now() - t)
    check('滚动时露出空白', filled())
    const n = Number(/第 (\d+) 项/.exec(top())?.[1] ?? 0)
    check(`滚动时跳了：${last} 到 ${n}`, n >= last && n - last < 40)
    last = n
    most = Math.max(most, elements())
  }
  check(`没滚动：${last}`, last > 300)
  // 再滚回去，要回到开头
  for (let i = 0; i < 70; i++) { box.scrollTop -= 300; await frame() }
  check('滚不回开头', box.scrollTop === 0 && top().includes('很大的文件'))

  for (const where of [0.1, 0.3, 0.6, 0.9]) {
    box.scrollTop = box.scrollHeight * where
    await frame()
    check(`滚到 ${where} 是空的`, filled())
    most = Math.max(most, elements())
  }
  box.scrollTop = box.scrollHeight
  await sleep(100)
  check('到不了底', !![...box.querySelectorAll('a')].find((a) => a.textContent === '回去') && Math.abs(box.scrollHeight - box.scrollTop - box.clientHeight) < 2)

  // 跳到中间的标题
  ;[...box.querySelectorAll('a')].find((a) => a.textContent === '到中间')!.click()
  const heading = [...box.querySelectorAll('h2')].find((h) => h.textContent === '第 45000 节')
  check('没跳到标题', !!heading && Math.abs(heading.getBoundingClientRect().top - box.getBoundingClientRect().top) < 40)

  // 全选复制的是整份原文
  box.focus()
  box.dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyA', key: 'a', ctrlKey: true, bubbles: true, cancelable: true }))
  const copy = new ClipboardEvent('copy', { clipboardData: new DataTransfer(), bubbles: true, cancelable: true })
  box.dispatchEvent(copy)
  check('全选没复制整份', (copy.clipboardData?.getData('text/plain').length ?? 0) > 5_000_000)
  getSelection()?.removeAllRanges()

  watch.disconnect()
  Object.assign(out, { bigElements: most, bigWorst: Math.round(worst), bigScroll: Math.round(slow.sort((a, b) => a - b).at(-1)!) })
  check(`页面上东西太多：${most}`, most < 5000)
}
