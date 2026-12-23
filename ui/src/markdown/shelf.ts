// 一长串段落只把屏幕附近的放进页面，上下用空白撑着，所以多长的文件都占一样多的内存。只管摆放，不认识内容
import { el } from '../label.ts'

export interface Item { make(): HTMLElement; /** 没量过时估计多高 */ guess: number }

const ALL = 16 // 不超过这么多段就全放进去
const KEPT = 200 // 选中的最多跨这么多段，再多就不留了
const PADDING = 44 // 整页上下边距加起来
const TALLEST = 15_000_000 // 浏览器里太高的元素画不对，超过就压缩空白

export class Shelf {
  private items: Item[] = []
  private heights: number[] = []
  private nodes = new Map<number, HTMLElement>()
  private from = 0
  private to = 0
  private above = el('div', 'space')
  private below = el('div', 'space')
  /** 屏幕顶上是第几段、在那段里往下多少 */
  private index = 0
  private offset = 0
  /** 滚到底了，下面量出来更高也要贴着底 */
  private bottom = false
  private squeeze = 1
  private resized = new ResizeObserver(() => this.layout())

  constructor(private box: HTMLElement) {
    box.append(this.above, this.below)
    box.addEventListener('scroll', () => { if (this.locate()) this.layout() }, { passive: true })
    this.resized.observe(box)
  }

  /** 换一批，看到哪还停在哪 */
  set(items: Item[]) {
    this.mount(0, 0)
    this.heights = items.map((item, i) => (item.guess === this.items[i]?.guess ? this.heights[i]! : item.guess))
    this.items = items
    this.squeeze = Math.max(1, this.sum(0, items.length) / TALLEST)
    this.layout()
  }

  /** 是不是所有段都在页面上 */
  get whole() { return this.from === 0 && this.to === this.items.length }

  /** 看到哪了：整数是第几段，小数是在那段里走了几成 */
  get position() { return this.index + Math.min(0.999, this.offset / (this.heights[this.index] || 1)) }
  set position(p: number) {
    this.bottom = false
    this.index = Math.floor(p)
    this.offset = 0
    this.layout()
    this.offset = (p % 1) * (this.heights[this.index] ?? 0)
    this.layout()
  }

  /** 滚到某一段，里面的 find 那里对齐到顶上 */
  show(index: number, find: (node: HTMLElement) => HTMLElement | undefined) {
    this.position = index
    const node = this.nodes.get(this.index), target = node && find(node)
    if (!target) return
    this.offset = target.getBoundingClientRect().top - node.getBoundingClientRect().top
    this.layout()
  }

  private sum(from: number, to: number) {
    let all = 0
    for (let i = from; i < to; i++) all += this.heights[i]!
    return all
  }

  /** 照现在的滚动条算出看到哪。和记着的一样就给 false */
  private locate() {
    const { box } = this, top = box.scrollTop, start = this.above.offsetHeight, before = this.index, offset = this.offset
    this.bottom = top > 0 && top + box.clientHeight >= box.scrollHeight - 1
    let left = 0
    if (top < start) [this.index, left] = [0, top * (this.sum(0, this.from) / start)]
    else [this.index, left] = [this.from, top - start]
    const mounted = this.sum(this.from, this.to)
    if (top > start + mounted) [this.index, left] = [this.to, (top - start - mounted) * this.squeeze]
    this.offset = left
    this.settle()
    return before !== this.index || Math.abs(offset - this.offset) > 1
  }

  /** 让 offset 落在 index 那段里面 */
  private settle() {
    const last = Math.max(0, this.items.length - 1)
    if (this.bottom) [this.index, this.offset] = [last, (this.heights[last] ?? 0) + PADDING - this.box.clientHeight]
    if (this.index > last) [this.index, this.offset] = [last, 0]
    while (this.offset < 0 && this.index > 0) this.offset += this.heights[--this.index]!
    while (this.index < last && this.offset >= this.heights[this.index]!) this.offset -= this.heights[this.index++]!
    this.offset = Math.max(0, this.offset)
  }

  private layout() {
    const { box, heights, items } = this, ready = box.isConnected && box.clientWidth > 0
    // 放进去才知道真的多高，高度变了要再看够不够
    for (let tries = 0; tries < 8; tries++) {
      this.settle()
      this.mount(...this.range(ready ? box.clientHeight : 1000))
      if (!ready) return
      let changed = false
      for (const [i, node] of this.nodes) {
        const { height } = node.getBoundingClientRect()
        if (Math.abs(height - heights[i]!) > 0.1) { heights[i] = height; changed = true }
      }
      this.above.style.height = `${this.sum(0, this.from) / this.squeeze}px`
      this.below.style.height = `${this.sum(this.to, items.length) / this.squeeze}px`
      const top = this.above.offsetHeight + this.sum(this.from, this.index) + this.offset
      if (Math.abs(box.scrollTop - top) > 1) {
        box.scrollTop = top
        changed = this.locate() || changed // 到底了，滚不了那么多
      }
      if (!changed) return
    }
  }

  /** 屏幕上下各多放一屏，选中的也留着 */
  private range(view: number): [number, number] {
    const { heights } = this, n = this.items.length
    if (n <= ALL) return [0, n]
    let from = this.index, to = this.index
    for (let y = this.offset - view; y < 0 && from > 0;) y += heights[--from]!
    for (let y = -this.offset; y < view * 2 && to < n;) y += heights[to++]!
    const selection = getSelection()
    if (selection && !selection.isCollapsed) for (const node of [selection.anchorNode, selection.focusNode]) {
      const i = this.indexOf(node)
      if (i !== undefined && Math.abs(i - this.index) < KEPT) [from, to] = [Math.min(from, i), Math.max(to, i + 1)]
    }
    return [from, to]
  }

  private indexOf(node: Node | null) {
    while (node && node.parentNode !== this.box) node = node.parentNode
    for (const [i, x] of this.nodes) if (x === node) return i
    return undefined
  }

  private mount(from: number, to: number) {
    if (from >= this.to || to <= this.from) {
      while (this.from < this.to) this.remove(this.from++)
      this.from = this.to = from
    }
    while (this.from < from) this.remove(this.from++)
    while (this.to > to) this.remove(--this.to)
    while (this.from > from) this.above.after(this.make(--this.from))
    while (this.to < to) this.below.before(this.make(this.to++))
  }

  private make(i: number) {
    const node = this.items[i]!.make()
    this.nodes.set(i, node)
    this.resized.observe(node)
    return node
  }

  private remove(i: number) {
    const node = this.nodes.get(i)!
    this.resized.unobserve(node)
    node.remove()
    this.nodes.delete(i)
  }
}
