// 连接窗口顶上的画：左边是这台电脑，右边是服务器，中间一束光丝。连到哪一步，光就走到哪
import { svg } from './icons'

/** idle 还没连；ask 停在半路等人确认；fail 缩回来变红；其余是连接的几步 */
export type Stage = 'idle' | 'dial' | 'login' | 'check' | 'install' | 'open' | 'ask' | 'fail'

const REACH: Record<Stage, number> = { idle: 0.16, dial: 0.42, login: 0.66, check: 0.84, install: 0.93, open: 1, ask: 0.5, fail: 0.24 }
const THREADS = [
  'M56 32C122 6 232 60 312 32',
  'M56 32C112 54 250 8 312 32',
  'M56 32C142 22 220 44 312 32',
]
const LAPTOP = 'M13 21.5a3 3 0 0 1 3-3h20a3 3 0 0 1 3 3v15H13zM8 41.5h36'
const RACK = 'M325 19a3 3 0 0 1 3-3h24a3 3 0 0 1 3 3v8a3 3 0 0 1-3 3h-24a3 3 0 0 1-3-3zM325 37a3 3 0 0 1 3-3h24a3 3 0 0 1 3 3v8a3 3 0 0 1-3 3h-24a3 3 0 0 1-3-3zM340 23h8M340 41h8'

export class Tether {
  readonly el = svg('tether',
    ...THREADS.map((d): [string, string] => [d, 'wire']),
    ...THREADS.map((d, i): [string, string] => [d, `halo t${i}`]),
    ...THREADS.map((d, i): [string, string] => [d, `thread t${i}`]),
    [THREADS[2]!, 'run'], [LAPTOP, 'end here'], [RACK, 'end there'], ['M331 23h.01M331 41h.01', 'lamps'])

  constructor() {
    this.el.setAttribute('viewBox', '0 0 368 64')
    for (const p of this.el.querySelectorAll('.halo, .thread, .run')) p.setAttribute('pathLength', '1')
    this.show('idle')
  }

  show(stage: Stage) {
    this.el.dataset.stage = stage
    this.el.style.setProperty('--reach', String(REACH[stage]))
  }
}
