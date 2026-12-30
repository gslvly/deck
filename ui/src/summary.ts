// 一句话说清所有机器上的会话，主窗口的标题栏和右下角入口都显示它
import type { Machine, SessionState } from './bridge'

export interface Summary {
  state: 'idle' | 'busy' | 'approval' | 'done' | 'joining' | 'off' | 'boot'
  text: string
}
type Known = Pick<SessionState, 'run' | 'alert'>
type Here = Pick<Machine, 'label' | 'state'>

/** 要人处理的排前面：待审批、等着连服务器、已完成，再是正在用的那台没连上、运行中。
 *  sessions 是连着的那些机器上的，数是合计；here 是正在用的那台；alone 是只有本机，不用说是哪台；doors 是几台服务器在等用户连 */
export function summary(sessions: Known[], here: Here, alone: boolean, doors = 0): Summary {
  const count = (kind: string) => sessions.filter((s) => s.alert?.kind === kind).length
  const name = alone ? '' : shorten(here.label)
  if (count('approval')) return { state: 'approval', text: `${count('approval')} 待审批` }
  if (doors) return { state: 'approval', text: `${doors} 台等你连接` }
  if (count('done')) return { state: 'done', text: `${count('done')} 已完成` }
  if (here.state !== 'on') return here.state === 'joining' ? { state: 'joining', text: `正在连接 ${name}`.trimEnd() } : { state: 'off', text: `未连接 ${name}`.trimEnd() }
  const busy = sessions.filter((s) => s.run).length
  return busy ? { state: 'busy', text: `${busy} 运行中` } : { state: 'idle', text: name || 'Deck' }
}

/** 名字短到标题栏放得下：去掉用户名、端口，再长就截断 */
export function shorten(host: string) {
  const name = host.replace(/^ssh:\/\//, '').replace(/^.*@/, '').replace(/:\d+$/, '')
  return name.length > 16 ? `${name.slice(0, 15)}…` : name
}
/** 主窗口刚打开，bridge 还没就绪 */
export const BOOTING: Summary = { state: 'boot', text: '连接中' }
