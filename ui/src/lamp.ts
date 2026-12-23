// 会话前面的状态灯：在忙是一颗绕圈的光点，等人是一明一暗的暖灯，做完是一个绿勾。样子在 base.css
import type { SessionState } from './bridge'
import { dotClass, el } from './label'
import { hue } from './light/weave'

type Known = Pick<SessionState, 'alert' | 'run' | 'quiet'> & { sid?: number }

/** 绕一圈多少毫秒 */
const ROUND = 1250
/** 转到哪了只看时钟：列表重建、中间停过，都接得上 */
const angle = () => `${((performance.now() / ROUND) % 1).toFixed(3)}turn`

/** 页面上所有绕着圈的灯走一步，返回有没有。它们和光丝在同一帧里画，窗口一秒不用多合成几十遍 */
export function turn() {
  const all = document.querySelectorAll<HTMLElement>('.dot.busy:not(.quiet)'), at = angle()
  for (const dot of all) dot.style.setProperty('--turn', at)
  return all.length > 0
}

/** 把一盏灯改成这个会话现在的样子。没变就不碰，动画才不会从头来 */
export function light(dot: HTMLElement, s: Known) {
  const name = dotClass(s), color = s.sid === undefined ? '' : String(hue(s.sid))
  if (dot.className !== name) dot.className = name
  if (color && dot.dataset.hue !== color) dot.dataset.hue = color
  return dot
}

/** 新的一盏 */
export function lamp(s: Known) {
  const dot = el('span')
  dot.style.setProperty('--turn', angle())
  dot.style.setProperty('--since', `${-Math.round(performance.now())}ms`)
  return light(dot, s)
}
