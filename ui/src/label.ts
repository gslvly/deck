// 会话显示成什么名字：智能体用标题，普通终端用目录名
import type { SessionState } from './bridge'

const SHELLS = ['bash', 'zsh', 'fish', 'sh']
/** 秘书的终端不在哪个工作台里，用它占着工作台的位置，不会和路径重。外壳 crew.go 里也是这个 */
export const SECRETARY = 'deck:secretary'
export const base = (p: string) => p.replace(/\/+$/, '').split('/').pop() || '/'
/** 开着 shell 以外的程序，不一定在干活 */
export const occupied = (s: Pick<SessionState, 'fg'>) => !!s.fg && !SHELLS.includes(s.fg)
export const label = (s: Pick<SessionState, 'role' | 'fg' | 'title' | 'cwd'>) => (s.role === 'secretary' ? '秘书' : occupied(s) ? s.title || s.fg : base(s.cwd))
export const dotClass = (s: Pick<SessionState, 'alert' | 'run' | 'quiet'>) => `dot ${urgent([s])}`

/** 几个会话里最要紧的状态：待审批优先，其次已完成、运行中。这些会话都有一阵没动静了，后面带上 quiet */
export function urgent(list: Pick<SessionState, 'alert' | 'run' | 'quiet'>[]) {
  for (const kind of ['approval', 'done', 'busy'] as const) {
    const those = list.filter((s) => (s.alert?.kind ?? (s.run ? 'busy' : '')) === kind)
    if (those.length) return those.every((s) => s.quiet) ? `${kind} quiet` : kind
  }
  return ''
}
/** 重名的工作台带上上一级，分得清 */
export const parentHint = (path: string, all: string[]) =>
  all.filter((p) => base(p) === base(path)).length > 1 ? base(path.slice(0, path.lastIndexOf('/'))) : ''

export function el<K extends keyof HTMLElementTagNameMap>(tag: K, className = '', textContent = ''): HTMLElementTagNameMap[K] {
  return Object.assign(document.createElement(tag), { className, textContent })
}

/** 里面只留这几个，按这个顺序。位置对的不碰：重新插一遍的话，它的动画会从头来。所以先拿掉不要的，再摆 */
export function arrange(parent: Element, wanted: Element[]) {
  const keep = new Set(wanted)
  for (const e of [...parent.children]) if (!keep.has(e)) e.remove()
  wanted.forEach((e, i) => { if (parent.children[i] !== e) parent.insertBefore(e, parent.children[i] ?? null) })
}
