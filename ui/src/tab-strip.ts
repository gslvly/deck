// 标签条：一条磨砂玻璃里放着标签，激活的是一块会滑过去的透镜。这里只管摆放、滑动和报告点击，玻璃由标题栏画
import type { SessionState } from './bridge'
import { iconButton } from './icons'
import { arrange, el, label } from './label'
import { lamp, light } from './lamp'
import { scatter } from './light/dust'
import type { Box } from './light/picture'
import { Spring } from './light/spring'
import { keyName } from './platform'

export type TabInfo = Pick<SessionState, 'sid' | 'role' | 'cwd' | 'fg' | 'title' | 'run' | 'quiet' | 'alert' | 'look'>
interface Item { el: HTMLElement; x: number; w: number; slide: Spring; moved?: boolean }
interface Tab extends Item { sid: number; dot: HTMLElement; name: HTMLElement }

const PAD = 3 // 标签和玻璃边之间留的缝

export class TabStrip {
  onPick = (_sid: number) => {}
  onClose = (_sid: number) => {}
  onAdd = () => {}
  /** 位置变了，要重画 */
  onChange = () => {}
  private strip = el('div', 'strip')
  private add: Item = { el: iconButton('add', '新终端', { keys: keyName('T', true), className: 'new' }), x: 0, w: 0, slide: new Spring(0, 26) }
  private tabs: Tab[] = []
  private active?: Tab
  /** 透镜的左右两边各追各的，朝着走的那边快一点，所以会拉长 */
  private left = new Spring(0)
  private right = new Spring(0)
  private scroll = new Spring(0, 20)
  private box: Box = { x: 0, y: 0, w: 0, h: 0 }
  private view = { x: 0, w: 0 }
  /** 哪头还有滚出去的 */
  private more = { left: false, right: false }

  constructor(private host: HTMLElement) {
    host.append(this.strip, this.add.el)
    this.add.el.onclick = () => this.onAdd()
    this.strip.onwheel = (e) => this.scrollTo(this.scroll.target + e.deltaY + e.deltaX) // 标签多得放不下时，滚轮左右滚
    new ResizeObserver(() => { this.measure(false); this.onChange() }).observe(host)
  }

  /** 列出这些标签。on：有工作台才显示；canAdd：给不给「新终端」，秘书那里没有 */
  show(list: TabInfo[], active: number | undefined, on: boolean, canAdd = true) {
    const old = new Map(this.tabs.map((t) => [t.sid, t])), before = this.active
    let changed = this.host.hidden === on || this.add.el.hidden === canAdd
    this.host.hidden = !on
    this.add.el.hidden = !canAdd
    this.tabs = list.map((s) => old.get(s.sid) ?? this.create(s))
    list.forEach((s, i) => { if (this.update(this.tabs[i]!, s)) changed = true })
    // 关掉的一两个化成光点散掉；整批换掉的是切了工作台，不用
    const gone = [...old.values()].filter((t) => !list.some((s) => s.sid === t.sid))
    if (list.length && gone.length < old.size) for (const t of gone.slice(0, 2)) void scatter(t.name)
    const els = this.tabs.map((t) => t.el)
    if (els.length !== this.strip.children.length || els.some((x, i) => x !== this.strip.children[i])) changed = true
    arrange(this.strip, els)
    this.active = this.tabs.find((t) => t.sid === active)
    for (const t of this.tabs) t.el.classList.toggle('active', t === this.active)
    if (changed || this.active !== before) this.measure(true, !before) // 激活的那张要给关闭按钮让位，宽度也会变
    if (this.active !== before) this.reveal()
    this.onChange()
  }

  /** 过了 dt 秒。返回还动不动 */
  step(dt: number) {
    let moving = false
    for (const t of [...this.tabs, this.add]) {
      const going = t.slide.step(dt)
      if (!going && !t.moved) continue
      t.el.style.translate = going ? `${t.slide.value.toFixed(2)}px` : ''
      t.moved = going
      moving = true
    }
    if (this.scroll.step(dt)) {
      this.strip.scrollLeft = this.scroll.value
      moving = true
    }
    for (const s of [this.left, this.right]) if (s.step(dt)) moving = true
    return moving
  }

  /** 现在看上去各在哪儿，按标题栏左上角算 */
  get picture() {
    const { box } = this, last = this.add.el.hidden ? this.tabs.at(-1) : this.add, end = last ? last.x + last.w + last.slide.value + PAD : 0
    if (!box.w || !last) return { tabs: [] }
    const x0 = box.x + this.view.x - this.scroll.value, y = box.y + PAD, h = box.h - PAD * 2
    const tray = { ...box, w: end }, left = box.x + this.view.x
    // 那头还有滚出去的，就在边上淡掉（和 .more-left、.more-right 一致）；没有就放到外面去，不碍着玻璃边上的光
    const view = { left: left - (this.more.left ? 0 : 60), right: left + this.view.w + (this.more.right ? 0 : 60) }
    const tabs = this.tabs.map((t) => ({ sid: t.sid, box: { x: x0 + t.x + t.slide.value, y, w: t.w, h } }))
    return { tray, tabs, view, lens: this.active && { sid: this.active.sid, box: { x: x0 + this.left.value, y, w: Math.max(h, this.right.value - this.left.value), h } } }
  }

  private create(s: TabInfo): Tab {
    const tab = el('div', 'tab'), dot = lamp(s), name = el('span', 'name'), x = iconButton('close', '关闭', { keys: keyName('W', true), className: 'close' })
    x.onclick = (e) => { e.stopPropagation(); this.onClose(s.sid) }
    tab.onmousedown = (e) => {
      if (e.button || (e.target as Element).closest('button')) return
      e.preventDefault()
      this.onPick(s.sid)
    }
    tab.append(dot, name, x)
    return { sid: s.sid, el: tab, dot, name, x: -1, w: 0, slide: new Spring(0, 26) }
  }

  /** 返回宽度是不是可能变了 */
  private update(t: Tab, s: TabInfo) {
    light(t.dot, s)
    if (t.el.title !== s.cwd) t.el.title = s.cwd
    const name = label(s), changed = t.name.textContent !== name
    if (changed) t.name.textContent = name
    return changed
  }

  /** 摆好以后量一遍。slide：原来就在的，从刚才的位置滑到新位置；jump：透镜直接出现在那儿，不滑 */
  private measure(slide = true, jump = !slide) {
    const { host, strip } = this
    for (const t of [...this.tabs, this.add]) {
      const x = t.el.offsetLeft, was = t.x
      t.x = x
      t.w = t.el.offsetWidth
      if (was < 0 || !this.box.w) t.slide.jump(0)
      else if (slide && was !== x) { t.slide.value += was - x; t.slide.target = 0 }
    }
    this.box = { x: host.offsetLeft, y: host.offsetTop, w: host.offsetWidth, h: host.offsetHeight }
    this.view = { x: strip.offsetLeft, w: strip.clientWidth }
    this.scrollTo(this.scroll.target)
    this.aim(jump)
  }

  /** 透镜对准激活的标签 */
  private aim(jump = false) {
    const { active, left, right } = this
    if (!active) return
    const from = active.x, to = from + active.w
    if (left.target === from && right.target === to) return // 正在去的路上，不打断
    if (jump) { left.jump(from); right.jump(to); return }
    const ahead = from > left.value
    left.speed = ahead ? 17 : 27
    right.speed = ahead ? 27 : 17
    left.target = from
    right.target = to
  }

  private reveal() {
    const { active, view, scroll } = this
    if (!active) return
    this.scrollTo(Math.min(Math.max(scroll.target, active.x + active.w + 24 - view.w), active.x - 24))
  }

  private scrollTo(x: number) {
    const last = this.tabs.at(-1), most = Math.max(0, (last ? last.x + last.w : 0) - this.view.w)
    this.scroll.target = Math.min(Math.max(0, x), most)
    this.more = { left: this.scroll.target > 1, right: this.scroll.target < most - 1 }
    this.strip.classList.toggle('more-left', this.more.left)
    this.strip.classList.toggle('more-right', this.more.right)
    this.onChange()
  }
}
