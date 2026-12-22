// 自测 Markdown：渲染、图片、链接、源码来回切，文件里的脚本不能执行。文件由 scripts/verify.sh 备好
import type { Bridge } from './bridge'
import { sleep, text, until } from './selftest'
import { openFile, pane } from './selftest-preview'
import type { Sessions } from './sessions'

const ROOT = '/tmp/deck-web-markdown'

export async function markdownTest(_bridge: Bridge, sessions: Sessions, out: Record<string, unknown>) {
  const view = () => document.querySelector<HTMLElement>('.markdown')!
  const link = (name: string) => [...view().querySelectorAll('a')].find((a) => a.textContent === name)!
  const check = (what: string, ok: boolean) => { if (!ok) throw new Error(`${what}；${view()?.innerHTML.slice(0, 1500)}`) }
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
}
