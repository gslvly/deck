// 一句话说清所有会话的状况，主窗口的标题栏和右下角入口都显示它
import type { SessionState } from './bridge'

export interface Summary {
  state: 'idle' | 'busy' | 'approval' | 'done' | 'off' | 'boot'
  text: string
}
type Known = Pick<SessionState, 'run' | 'alert'>

/** 要人处理的排前面：待审批、已完成、运行中 */
export function summary(sessions: Known[], connected: boolean): Summary {
  const count = (kind: string) => sessions.filter((s) => s.alert?.kind === kind).length
  if (!connected) return { state: 'off', text: '未连接' }
  if (count('approval')) return { state: 'approval', text: `${count('approval')} 待审批` }
  if (count('done')) return { state: 'done', text: `${count('done')} 已完成` }
  const busy = sessions.filter((s) => s.run).length
  return busy ? { state: 'busy', text: `${busy} 运行中` } : { state: 'idle', text: 'Deck' }
}
/** 主窗口刚打开，WSL 那头还没就绪 */
export const BOOTING: Summary = { state: 'boot', text: '连接中' }
