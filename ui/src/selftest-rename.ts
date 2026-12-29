// 自测目录树里的改名：在原地填，展开着的还展开着，右侧开着的文件跟过去，能撤销
import type { Bridge } from './bridge'
import { dialog, sleep, until } from './selftest'
import { check, naming, pick, press, row, visible } from './selftest-folders'
import { pane } from './selftest-preview'

export async function renameTest(bridge: Bridge, api: string, run: (cmd: string) => void) {
  const docs = `${api}/docs`, old = `${docs}/甲`, now = `${docs}/丙`
  const error = () => document.querySelector('.naming .error')?.textContent ?? ''
  const picked = () => { const i = naming()!; return i.value.slice(i.selectionStart!, i.selectionEnd!) }
  const key = (key: string, more: KeyboardEventInit = {}) => document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...more }))
  const undo = () => key('z', { code: 'KeyZ', ctrlKey: true })
  const where = () => document.querySelector('.preview .hint')!.textContent
  const rename = (name: string) => { naming()!.value = name; press('Enter') }

  run(`mkdir -p ${old}/乙 ${docs}/丁; echo 原来的 > ${old}/乙/a.txt`)
  for (const dir of [docs, old, `${old}/乙`]) {
    await until(`列出 ${dir}`, () => visible(dir))
    row(dir)!.click()
  }
  await until('都展开', () => visible(`${old}/乙/a.txt`))
  row(`${old}/乙/a.txt`)!.click()
  await until('打开文件', () => pane.value === '原来的\n')
  pane.type('改过，', 0)

  // 在原来那一行上填；没改、按 Esc 都算了
  await sleep(600) // 刚展开的行还在往下落
  const top = row(old)!.getBoundingClientRect().top
  pick(old, '重命名')
  const over = naming()!.closest('.row')!.getBoundingClientRect().top
  check(`没盖住原来那一行：${top} → ${over}`, getComputedStyle(row(old)!).visibility === 'hidden' && Math.abs(over - top) < 1)
  check(`文件夹该选中整个名字：${picked()}`, picked() === '甲' && document.activeElement === naming())
  press('Enter')
  check('没改名字，回车没收起', !naming() && visible(old))
  pick(old, '重命名')
  naming()!.value = '不要'
  press('Escape')
  check('Esc 没取消，或焦点没回终端', !naming() && !!document.activeElement?.closest('#terms'))

  // 文件夹：重名有提示；改好后里面还展开着、接着跟磁盘更新，开着的文件和没保存的修改都在
  pick(old, '重命名')
  rename('丁')
  await until('提示重名', () => /已经有「丁」/.test(error()))
  rename('丙')
  await until('改好，里面还展开着', () => !naming() && !row(old) && visible(`${now}/乙/a.txt`))
  check(`开着的文件没跟过去：${where()}`, where() === `${now}/乙` && pane.dirty && pane.value === '改过，原来的\n')
  await sleep(500) // 老路径上迟到的通知也来过了
  run(`touch ${now}/乙/新的`)
  await until('改名后继续更新', () => visible(`${now}/乙/新的`))
  check(`不该有提示：${pane.notice}`, !pane.notice)

  // 文件：F2，后缀不选中；换了后缀，没保存的也在；存到新的里
  const file = `${now}/乙/a.txt`, md = `${now}/乙/b.md`
  row(file)!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
  key('F2')
  check(`F2 没开始改名，或选得不对：${naming() && picked()}`, !!naming() && picked() === 'a')
  rename('b.md')
  await until('文件改好', () => !naming() && !row(file) && visible(md))
  check('换了后缀，修改没了', pane.title === 'b.md' && pane.dirty && pane.value === '改过，原来的\n')
  pane.editor!.focus()
  pane.save()
  await until('存好', () => !pane.dirty)
  check(`存错了地方：${pane.notice}`, (await bridge.call<{ text?: string }>('read', { path: md })).text === '改过，原来的\n' && !pane.notice)

  // 撤销：一步步改回去，开着的文件也跟着
  row(md)!.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }))
  undo()
  await until('撤销文件改名', () => visible(file) && !row(md) && pane.title === 'a.txt')
  undo()
  await until('撤销文件夹改名', () => visible(old) && !row(now) && where() === `${old}/乙`)
  await sleep(500)
  check(`撤销后不该有提示：${pane.notice}${dialog.detail}`, !pane.notice && !dialog.title && pane.value === '改过，原来的\n')

  document.querySelector<HTMLElement>('.preview .close')!.click()
  await until('预览关掉', () => !pane.el.offsetParent)
  run(`rm -r ${old} ${docs}/丁`)
  await until('收拾干净', () => !row(old) && !row(`${docs}/丁`))
  row(docs)!.click()
}
