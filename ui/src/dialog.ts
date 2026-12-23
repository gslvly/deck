// 问一句、说一句的小窗，代替系统的 confirm 和 alert：长得和别处一样，也不会把页面卡住
import { el } from './label'

export interface Question { title: string; detail?: string; /** 按下去会做什么 */ yes: string; danger?: boolean }

/** 按 Esc、点「取消」或点窗外都算不要 */
export const ask = (q: Question) => open(q.title, q.detail, [['', '取消'], ['yes', q.yes, q.danger ? 'ok danger' : 'ok']])
export const tell = (title: string, detail = '') => open(title, detail, [['', '知道了', 'ok']])

function open(title: string, detail = '', buttons: [value: string, label: string, className?: string][]) {
  const dialog = el('dialog'), form = el('form'), footer = el('footer')
  form.method = 'dialog'
  footer.append(...buttons.map(([value, label, className = '']) => Object.assign(el('button', `key ${className}`, label), { value })))
  form.append(el('h2', '', title), ...(detail ? [el('p', '', detail)] : []), footer)
  dialog.append(form)
  dialog.onmousedown = (e) => { if (e.target === dialog) dialog.close() }
  document.body.append(dialog)
  dialog.showModal() // 关掉时浏览器会把焦点还回去
  footer.querySelector<HTMLElement>('.ok')!.focus()
  return new Promise<boolean>((done) => { dialog.onclose = () => { dialog.remove(); done(dialog.returnValue === 'yes') } })
}

// 开着的时候，按键只归它：Tab、回车、Esc 照常，别处的快捷键都收不到
for (const type of ['keydown', 'keyup'] as const) {
  addEventListener(type, (e) => { if (document.querySelector('dialog[open]')) e.stopImmediatePropagation() }, true)
}
