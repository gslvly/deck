// 会话显示成什么名字：智能体用标题，普通终端用目录名
import type { SessionState } from './bridge'

const SHELLS = ['bash', 'zsh', 'fish', 'sh']
export const base = (p: string) => p.replace(/\/+$/, '').split('/').pop() || '/'
export const running = (s: Pick<SessionState, 'fg'>) => !!s.fg && !SHELLS.includes(s.fg)
export const label = (s: Pick<SessionState, 'fg' | 'title' | 'cwd'>) => (running(s) ? s.title || s.fg : base(s.cwd))
export const dotClass = (s: Pick<SessionState, 'alert' | 'busy'>) => `dot ${s.alert?.kind ?? (s.busy ? 'busy' : '')}`

/** 几个会话里最要紧的状态：待审批优先，其次已完成、运行中 */
export const urgent = (list: Pick<SessionState, 'alert' | 'busy'>[]) =>
  (['approval', 'done'] as const).find((k) => list.some((s) => s.alert?.kind === k)) ?? (list.some((s) => s.busy) ? 'busy' : '')
/** 重名的工作台带上上一级，分得清 */
export const parentHint = (path: string, all: string[]) =>
  all.filter((p) => base(p) === base(path)).length > 1 ? base(path.slice(0, path.lastIndexOf('/'))) : ''

export function el<K extends keyof HTMLElementTagNameMap>(tag: K, className = '', textContent = ''): HTMLElementTagNameMap[K] {
  return Object.assign(document.createElement(tag), { className, textContent })
}
