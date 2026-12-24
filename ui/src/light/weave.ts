// 把会话织成光丝：在忙的是那台机器的颜色、等人的暖光、做完的绿光；终端输出得越多，摆得越厉害。只管算，不管画
import type { SessionState } from '../bridge'
import { mix, shades } from '../machine/look.ts'
import { LAP, type Rgb, type Strand } from './picture.ts'
import { ease } from './spring.ts'

export type Kind = 'busy' | 'approval' | 'done' | 'idle' | 'off'
/** quiet：有一阵没动静了，静成一根线 */
export interface Thread { id: number; kind: Kind; quiet?: boolean; /** 在哪种外观的机器上，见 machine/look.ts */ look?: number }

/** 正面、背面的颜色。在忙的用那台机器的颜色，深浅有三种，分得开几个会话 */
const TINTS: Record<Exclude<Kind, 'busy'>, [Rgb, Rgb]> = {
  approval: [[1, 0.62, 0.18], [1, 0.3, 0.22]],
  done: [[0.28, 0.86, 0.5], [0.15, 0.75, 0.8]],
  idle: [[0.5, 0.57, 0.68], [0.5, 0.57, 0.68]],
  off: [[0.42, 0.42, 0.45], [0.42, 0.42, 0.45]],
}
/** 第几种深浅，标签前面的状态灯也用它 */
export const hue = (id: number) => id % 3
export const tints = ({ id, kind, look }: Pick<Thread, 'id' | 'kind' | 'look'>): [Rgb, Rgb] => {
  if (kind === 'busy') return shades(look ?? 0)[hue(id)]!
  if (kind !== 'idle' || look === undefined) return TINTS[kind]
  const [tint, shade] = shades(look)[0]!, grey = TINTS.idle[0]
  return [mix(tint, grey, 0.25), mix(shade, grey, 0.25)]
}

/** 会话里该有光丝的：真的在运行的，和有事找人的 */
export const threadsOf = (sessions: (Pick<SessionState, 'sid' | 'run' | 'alert' | 'quiet'> & { look?: number })[]): Thread[] =>
  sessions.filter((s) => s.alert || s.run).map((s) => ({ id: s.sid, kind: s.alert?.kind ?? 'busy', quiet: s.quiet, look: s.look }))

/** 平时摆多少、多亮，静下来时多亮：只剩一根细线，得亮些才看得清 */
const REST: Record<Kind, [energy: number, light: number, still: number]> = { busy: [0.2, 1, 1.9], approval: [0.32, 1.25, 2.6], done: [0, 2.1, 2.1], idle: [0, 1, 1], off: [0, 0.8, 0.8] }
const URGENT: Kind[] = ['approval', 'done', 'busy', 'idle', 'off']
const MOST = 6

interface Live extends Strand { id: number; kind: Kind; quiet: boolean; look?: number; heat: number; leaving: boolean }

export class Weave {
  private live = new Map<number, Live>()
  private time = 0

  /** 现在该有哪几束。一束都没有时，留一根静的；给了 look 就用那台机器的颜色，淡一点 */
  sync(threads: Thread[], rest: 'idle' | 'off' = 'idle', look?: number) {
    const wanted = new Map((threads.length ? threads : [{ id: 0, kind: rest, look }]).map((t) => [t.id, t]))
    for (const s of this.live.values()) s.leaving = !wanted.has(s.id)
    for (const { id, kind, quiet = false, look } of wanted.values()) {
      const s = this.live.get(id)
      if (s) Object.assign(s, { kind, quiet, look })
      else {
        const [tint, shade] = tints({ id, kind, look })
        this.live.set(id, { id, kind, quiet, look, tint, shade, presence: 0, mark: 1, energy: 0, phase: id * 1.7, seed: 1 + (id % 7) * 2.4, heat: 0, leaving: false })
      }
    }
  }

  /** 终端刚出了多少字。静下来的要等外壳说它醒了才算 */
  feed(id: number, size: number) {
    const s = this.live.get(id) ?? this.live.get(0)
    if (s && !s.quiet) s.heat = Math.min(6, s.heat + 0.012 * Math.log2(1 + size))
  }

  /** 过了 dt 秒。返回还动不动，不动就不用再画 */
  step(dt: number) {
    this.time += dt
    const all = [...this.live.values()], count = all.filter((s) => !s.leaving).length
    // 有人在等的时候，别的都暗下去；束数多了每束分到的光少一点，总的亮度差不多
    const top = URGENT.find((kind) => all.some((s) => s.kind === kind && !s.leaving)), asking = top === 'approval', share = 1 / Math.sqrt(Math.max(1, count * 0.6))
    let moving = false
    for (const s of all) {
      const [flow, light, still] = REST[s.kind], [tint, shade] = tints(s), rest = s.quiet ? 0 : flow
      const breath = rest && s.kind === 'approval' ? 0.3 * Math.sin(this.time * 2.6) : 0
      const presence = s.leaving ? 0 : ((rest ? light : still) + breath) * share * (asking && s.kind !== 'approval' ? 0.3 : 1)
      const energy = s.leaving ? 0 : rest + (1 - rest) * (1 - Math.exp(-s.heat))
      const mark = s.kind === top ? 1 : 0.08
      if (rest || s.heat > 0.004 || s.energy > 0.004 || Math.abs(presence - s.presence) > 0.004 || Math.abs(mark - s.mark) > 0.004) moving = true
      s.heat *= Math.exp(-dt / 0.8)
      s.presence = ease(s.presence, presence, dt, 0.28)
      s.mark = ease(s.mark, mark, dt, 0.28)
      s.energy = ease(s.energy, energy, dt, energy > s.energy ? 0.16 : 0.7)
      s.phase = (s.phase + dt * (s.energy > 0.004 ? 0.35 + 1.7 * s.energy : 0)) % LAP
      s.tint = blend(s.tint, tint, dt)
      s.shade = blend(s.shade, shade, dt)
      if (s.leaving && s.presence < 0.01) { this.live.delete(s.id); moving = true }
    }
    return moving
  }

  /** 现在有哪几束 */
  get kinds(): Thread[] { return [...this.live.values()].filter((s) => !s.leaving) }

  get strands(): Strand[] {
    const all = [...this.live.values()].sort((a, b) => URGENT.indexOf(a.kind) - URGENT.indexOf(b.kind) || a.id - b.id)
    return all.slice(0, MOST).sort((a, b) => a.id - b.id)
  }
}

const blend = (now: Rgb, to: Rgb, dt: number): Rgb => [ease(now[0], to[0], dt, 0.22), ease(now[1], to[1], dt, 0.22), ease(now[2], to[2], dt, 0.22)]
