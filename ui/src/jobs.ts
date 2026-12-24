// 侧栏底下：正在机器之间传的文件，传了多少，能停。颜色是服务器那台的，两头都是服务器就用来的那台
import type { Bridge, Job } from './bridge'
import { iconButton } from './icons'
import { arrange, el } from './label'
import { setLook } from './machine/look'

const UNITS = ['B', 'KB', 'MB', 'GB', 'TB']
/** 文件大小，像 12 MB、1.4 GB */
export function size(bytes: number) {
  let n = bytes, unit = 0
  while (n >= 1024 && unit < UNITS.length - 1) { n /= 1024; unit++ }
  return `${unit > 0 && n < 10 ? n.toFixed(1) : Math.floor(n)} ${UNITS[unit]}`
}

/** 传到哪了：知道一共多大就说百分之几 */
export const progress = ({ bytes, total }: Pick<Job, 'bytes' | 'total'>) =>
  (total ? `${Math.min(99, Math.floor((bytes / total) * 100))}%，共 ${size(total)}` : `已传 ${size(bytes)}`)

export interface MachineLabels { name(machine: string): string; look(machine: string): number }

class Row {
  readonly el = el('div', 'job')
  private far = el('span', 'far')
  private name = el('span', 'name')
  constructor(stop: () => void) {
    const text = el('div', 'text'), button = iconButton('close', '不传了')
    text.append(this.name, this.far)
    button.onclick = stop
    this.el.append(text, button, el('i', 'thread'))
  }

  show(job: Job, machines: MachineLabels) {
    const to = job.out ? '窗口外' : machines.name(job.to), from = machines.name(job.from)
    this.el.title = `${job.name}\n从 ${from} 到 ${to}`
    this.name.textContent = job.name
    this.far.textContent = `到 ${to} · ${progress(job)}`
    this.el.classList.toggle('known', job.total > 0)
    this.el.style.setProperty('--done', String(job.total ? Math.min(1, job.bytes / job.total) : 0))
    setLook(this.el, machines.look(job.from || job.to))
  }
}

export class Jobs {
  readonly el = el('div', 'jobs')
  private rows = new Map<number, Row>()

  constructor(bridge: Bridge, machines: MachineLabels) {
    this.el.setAttribute('role', 'status')
    bridge.on('jobs', ({ list }) => {
      for (const id of this.rows.keys()) if (!list.some((j) => j.id === id)) this.rows.delete(id)
      for (const job of list) {
        let row = this.rows.get(job.id)
        if (!row) this.rows.set(job.id, row = new Row(() => bridge.send('shell:job-stop', { job: job.id })))
        row.show(job, machines)
      }
      arrange(this.el, list.map((j) => this.rows.get(j.id)!.el))
    })
  }
}
