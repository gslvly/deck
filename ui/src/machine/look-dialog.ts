// 只换外观的小窗。在 Deck 里添加的服务器在编辑里换，~/.ssh/config 里的主机用这个
import { el } from '../label'
import { setLook } from './look'
import { LookPicker } from './look-picker'

/** 选中哪个，标题里的名字马上变成那种颜色。取消了返回 undefined */
export function pickLook(name: string, look: number, taken: number[]) {
  const dialog = el('dialog', 'look-dialog'), form = el('form'), footer = el('footer'), title = el('h2', '', `${name} 的外观`), picker = new LookPicker(look, taken)
  form.method = 'dialog'
  setLook(dialog, look)
  picker.onPick = (now) => setLook(dialog, now)
  footer.append(Object.assign(el('button', 'key', '取消'), { value: '' }), Object.assign(el('button', 'key ok', '保存'), { value: 'yes' }))
  form.append(title, picker.el, footer)
  dialog.append(form)
  dialog.onmousedown = (e) => { if (e.target === dialog) dialog.close() }
  document.body.append(dialog)
  dialog.showModal()
  picker.el.querySelector<HTMLElement>('[aria-pressed=true]')?.focus()
  return new Promise<number | undefined>((done) => {
    dialog.onclose = () => { dialog.remove(); done(dialog.returnValue === 'yes' && picker.value !== look ? picker.value : undefined) }
  })
}
