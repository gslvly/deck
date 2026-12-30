// 秘书要用的服务器没连着时的卡片：说清是哪台、要干什么，连不连由用户点。不能收起，不点就一直等着
import type { Door } from './bridge'
import { icon } from './icons'
import { el } from './label'
import { light } from './lamp'

export function doorCard(door: Door, from: HTMLElement, onAnswer: (yes: boolean) => void) {
  const card = el('div', 'card approval door'), row = el('div', 'row'), what = el('ul', 'what')
  const yes = el('button', 'key ok'), no = el('button', 'key', '不连')
  yes.append(icon('power'), el('span', '', door.text ? '再连一次' : '连接'))
  yes.onclick = () => onAnswer(true)
  no.onclick = () => onAnswer(false)
  row.append(yes, no)
  what.append(...door.what.map((line) => el('li', '', line)))
  card.append(light(el('span'), { alert: { kind: 'approval' }, run: false, quiet: true }), el('h3', '', '秘书想用这台服务器'), from, what)
  if (door.text) card.append(el('p', 'why', `没连上：${door.text}`))
  card.append(row)
  return card
}
