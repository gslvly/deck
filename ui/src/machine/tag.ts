// 徽记加名字，标明一样东西是哪台机器的
import type { Machine } from '../bridge'
import { el } from '../label'
import { Emblem } from './emblem'
import { setLook } from './look'

export function machineTag({ label, look, state }: Pick<Machine, 'label' | 'look' | 'state'>, px = 18) {
  const tag = el('span', 'machine-tag'), emblem = new Emblem(px)
  setLook(tag, look)
  emblem.show({ look, state, busy: false })
  tag.append(emblem.el, el('span', 'name', label))
  return tag
}
