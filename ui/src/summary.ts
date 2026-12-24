// 一句话说清所有会话的状况，主窗口的标题栏和右下角入口都显示它
import type { SessionState } from './bridge'

export interface Summary {
  state: 'idle' | 'busy' | 'approval' | 'done' | 'off' | 'boot'
  text: string
}
type Known = Pick<SessionState, 'run' | 'alert'>

/** 要人处理的排前面：待审批、已完成、运行中。host 是经 SSH 连的那台，本机和 WSL 是空的 */
export function summary(sessions: Known[], connected: boolean, host = ''): Summary {
  const count = (kind: string) => sessions.filter((s) => s.alert?.kind === kind).length
  if (!connected) return { state: 'off', text: `未连接 ${shorten(host)}`.trimEnd() }
  if (count('approval')) return { state: 'approval', text: `${count('approval')} 待审批` }
  if (count('done')) return { state: 'done', text: `${count('done')} 已完成` }
  const busy = sessions.filter((s) => s.run).length
  return busy ? { state: 'busy', text: `${busy} 运行中` } : { state: 'idle', text: shorten(host) || 'Deck' }
}

/** 主机名短到标题栏放得下：去掉用户名、端口，再长就截断 */
export function shorten(host: string) {
  const name = host.replace(/^ssh:\/\//, '').replace(/^.*@/, '').replace(/:\d+$/, '')
  return name.length > 16 ? `${name.slice(0, 15)}…` : name
}
/** 主窗口刚打开，bridge 还没就绪 */
export const BOOTING: Summary = { state: 'boot', text: '连接中' }
