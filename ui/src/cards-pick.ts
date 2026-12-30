// 现在该有哪几张卡片。没连着的机器上批不了、也收不起，先不弹；正在上面写回复的留着，写到一半不能没了
import type { Door, Machine, SessionState } from './bridge'

export type Asking = { id: number; session: SessionState } | { id: number; door: Door }

/** writing 看一张卡片上是不是正写着字。连接卡片不属于哪个会话，编号取负的 */
export function pick(sessions: SessionState[], machines: Machine[], doors: Door[], writing: (id: number) => boolean): Asking[] {
  const off = new Set(machines.filter((m) => m.state !== 'on').map((m) => m.id))
  return [
    ...sessions.filter((s) => s.alert && (s.card || (off.has(s.at) && writing(s.sid)))).map((session) => ({ id: session.sid, session })),
    ...doors.map((door) => ({ id: -door.n, door })),
  ]
}
