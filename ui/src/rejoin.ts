// 断线后接回还在跑的终端：哪些收掉、哪些接回，以及怎么把错过的输出补齐，不乱、不漏、不重

import type { Role } from './bridge'

/** 那头还开着的终端 */
export interface Kept { sid: number; ws: string; cwd: string; role?: Role }

/** gone 是已经不在的；all 是接下来该有的，按编号排，标签也是这个顺序 */
export function rejoin(have: number[], kept: Kept[]): { gone: number[]; all: Kept[] } {
  const alive = new Set(kept.map((k) => k.sid))
  return { gone: have.filter((sid) => !alive.has(sid)), all: kept.toSorted((a, b) => a.sid - b.sid) }
}

/** 外壳给每台机器分一段编号，一段这么多个 */
export const SLOT = 1_000_000
const slot = (sid: number) => Math.floor(sid / SLOT)

interface Piece { d: string; at: number }
interface Line { at: number; /** 有值就是还没轮到显示，先存着 */ held?: Piece[] }

/** 每个终端的输出收到哪了。at 是到这一段为止那头一共出了多少，不能接回的那种没有，是 0 */
export class Inbox {
  private lines = new Map<number, Line>()

  /** 收到一段输出。现在能写就返回 true；还没准备好的先存着 */
  take(sid: number, d: string, at = 0): boolean {
    const line = this.lines.get(sid)
    if (line && !line.held) {
      line.at = at || line.at
      return true
    }
    if (line) line.held!.push({ d, at })
    else this.lines.set(sid, { at: 0, held: [{ d, at }] })
    return false
  }

  /** 要去补输出了，之后收到的先存着；返回已经写到哪。以前存着没写的不要了，补来的里面会有 */
  hold(sid: number): number {
    const at = this.lines.get(sid)?.at ?? 0
    this.lines.set(sid, { at, held: [] })
    return at
  }

  /** 已经写到 from 了，返回存着的里面还没写过的，之后收到的直接写 */
  open(sid: number, from = 0): string[] {
    const rest = (this.lines.get(sid)?.held ?? []).filter((p) => !p.at || p.at > from)
    this.lines.set(sid, { at: rest.at(-1)?.at || from })
    return rest.map((p) => p.d)
  }

  drop(sid: number) { this.lines.delete(sid) }

  /** 一台机器的终端都没了，编号会从头来，以前存着的不能混进去。sid 是它的随便哪个终端 */
  forget(sid: number) {
    for (const x of [...this.lines.keys()]) if (slot(x) === slot(sid)) this.lines.delete(x)
  }
}
