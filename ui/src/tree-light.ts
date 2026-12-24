// 目录树里跟着鼠标走的光：一块底色在行之间滑，一根光丝从工作台沿着上级流到指着的那行，像绳子一样有弹性
import { el } from './label'
import { Loop } from './light/loop'
import { route, smooth } from './light/route'
import { Spring } from './light/spring'
import { TreeNode } from './tree'

const POINTS = 44
/** 鼠标停着时，光点跑完一趟歇多少毫秒再跑 */
const GAP = 500
const NS = 'http://www.w3.org/2000/svg'
const make = (tag: string, attributes: Record<string, string>, ...children: Element[]) => {
  const e = document.createElementNS(NS, tag)
  for (const [k, v] of Object.entries(attributes)) e.setAttribute(k, v)
  e.append(...children)
  return e
}

export class TreeLight {
  private glide = el('i', 'glide')
  private slide = new Spring(0, 46)
  private fade = make('linearGradient', { id: 'vine', gradientUnits: 'userSpaceOnUse' }, make('stop', { offset: '0', 'stop-opacity': '0' }), make('stop', { offset: '.5', 'stop-opacity': '.35' }), make('stop', { offset: '1', 'stop-opacity': '1' }))
  private lines = ['halo', 'line', 'spark', 'run'].map((name) => make('path', { class: name, pathLength: '1' }))
  private vine = make('svg', { class: 'vine' }, make('defs', {}, this.fade), ...this.lines)
  /** 越靠近末梢越软，换行时像甩出去的绳子 */
  private points = Array.from({ length: POINTS }, (_, i) => { const speed = 46 - 24 * (i / POINTS); return { x: new Spring(0, speed, 0.8), y: new Spring(0, speed, 0.8) } })
  private reach = new Spring(0, 15)
  /** 一颗光点从头跑到末梢，1 是跑完了 */
  private run = 1
  private beat = 0
  /** 去用别的窗口了，光点不用跑 */
  private away = false
  private row?: HTMLElement
  private loop = new Loop((dt) => this.tick(dt))

  constructor(private host: HTMLElement) {
    this.vine.setAttribute('aria-hidden', 'true')
    host.prepend(this.glide, this.vine)
    host.addEventListener('pointermove', (e) => this.point((e.target as Element).closest<HTMLElement>('.row')))
    host.addEventListener('pointerleave', () => this.point(null))
    addEventListener('blur', () => { this.away = true })
    addEventListener('focus', () => { this.away = false; if (this.run === 1) this.again() })
    // 展开、收起、磁盘有变化：行挪了地方，跟过去
    new MutationObserver(() => { if (this.row) requestAnimationFrame(() => this.place()) }).observe(host, { subtree: true, childList: true, attributes: true, attributeFilter: ['class'] })
  }

  private point(row: HTMLElement | null) {
    if (row === (this.row ?? null)) return
    const fresh = !this.row
    this.row = row ?? undefined
    this.glide.classList.toggle('on', !!row)
    if (row) {
      this.vine.setAttribute('data-look', row.closest<HTMLElement>('[data-look]')?.dataset.look ?? '0') // 光丝用那台机器的颜色
      this.place(fresh)
    }
    else this.reach.target = 0
    this.loop.wake()
  }

  /** 量出该在哪儿。fresh 是刚进来，直接出现，不从老地方滑过来 */
  private place(fresh = false) {
    const { row, host, slide, reach } = this
    if (!row?.isConnected || !row.offsetParent) return this.point(null)
    const box = host.getBoundingClientRect(), top = (r: HTMLElement) => r.getBoundingClientRect().top - box.top + host.scrollTop
    const at = top(row), moved = at !== slide.target
    if (fresh) slide.jump(at)
    slide.target = at
    const icons = []
    for (let n = TreeNode.at(row); n; n = n.parent) {
      const i = n.icon.getBoundingClientRect()
      icons.unshift({ x: i.left - box.left + i.width / 2, y: top(n.row) + n.row.offsetHeight / 2 })
    }
    if (icons.length < 2) reach.target = 0
    else {
      const hidden = reach.value < 0.02
      route(icons, POINTS).forEach(({ x, y }, i) => {
        const p = this.points[i]!
        if (hidden) { p.x.jump(x); p.y.jump(y) }
        p.x.target = x
        p.y.target = y
      })
      reach.target = 1
      if (moved || hidden) this.pulse()
    }
    this.loop.wake()
  }

  private pulse() {
    clearTimeout(this.beat)
    this.run = 0
    this.loop.wake()
  }

  /** 鼠标还停在那行，再跑一趟 */
  private again() {
    if (!this.row || this.away) return
    if (!this.row.isConnected || !this.row.offsetParent) return this.point(null)
    if (this.reach.target) this.pulse()
  }

  private tick(dt: number) {
    let moving = this.slide.step(dt)
    if (this.reach.step(dt)) moving = true
    for (const { x, y } of this.points) { if (x.step(dt)) moving = true; if (y.step(dt)) moving = true }
    if (this.run < 1) {
      this.run = Math.min(1, this.run + dt / 0.55)
      moving = true
      if (this.run === 1 && this.row) this.beat = window.setTimeout(() => this.again(), GAP)
    }
    this.draw()
    return moving
  }

  private draw() {
    this.glide.style.translate = `0 ${this.slide.value.toFixed(1)}px`
    const reach = Math.max(0, this.reach.value), shown = reach > 0.02
    this.vine.classList.toggle('on', shown)
    if (!shown) return
    const points = this.points.map((p) => ({ x: p.x.value, y: p.y.value })), d = smooth(points), a = points[0]!, b = points.at(-1)!
    for (const [k, v] of Object.entries({ x1: a.x, y1: a.y, x2: b.x, y2: b.y })) this.fade.setAttribute(k, v.toFixed(1))
    for (const line of this.lines) line.setAttribute('d', d)
    const [halo, line, spark, run] = this.lines as unknown as [Element, Element, Element, Element]
    for (const e of [halo, line]) e.setAttribute('stroke-dasharray', `${reach.toFixed(3)} 2`)
    for (const e of [spark, run]) {
      e.setAttribute('stroke-dashoffset', (0.14 - 1.14 * this.run).toFixed(3))
      e.setAttribute('opacity', this.run < 1 ? '1' : '0')
    }
  }
}
