// Markdown 排版页：先切成小段，看到哪排到哪
import { el } from '../label'
import { outline, type Outline } from './outline'
import { renderPart } from './render'
import { Shelf } from './shelf'
import { command } from '../platform'

export interface MarkdownHost {
  /** 本地图片，返回能放进 src 的地址 */
  image(path: string): Promise<string>
  openFile(path: string, anchor: string): void
  openUrl(url: string): void
}

const BIG = 200_000 // 超过这么多字就到后台切
const LINE = 20 // 没排过的一行大概多高

const decode = (s: string) => { try { return decodeURIComponent(s) } catch { return s } }

/** 相对 dir 的链接指向哪个文件、哪个标题 */
function resolve(dir: string, href: string) {
  const u = new URL(href, `file://${dir.split('/').map(encodeURIComponent).join('/')}/`)
  return { path: decode(u.pathname), anchor: decode(u.hash.slice(1)) }
}

export class MarkdownView {
  readonly el = el('div', 'markdown')
  private shelf = new Shelf(this.el)
  private text = ''
  private anchors: Outline['anchors'] = []
  private worker?: Worker
  /** 还没切好时要去的地方，切好了再去 */
  private later?: () => void
  private images = new Map<string, Promise<string>>()

  constructor(private dir: string, private host: MarkdownHost) {
    this.el.tabIndex = -1 // 点了之后能按 Esc 关、能复制
    // 任何链接都不能让这个页面自己跳走
    this.el.onclick = this.el.onauxclick = (e) => {
      const a = (e.target as Element).closest('a')
      if (!a) return
      e.preventDefault()
      if (e.button < 2) this.follow(a.getAttribute('href') ?? '')
    }
    this.el.onkeydown = (e) => {
      if (!command(e) || e.code !== 'KeyA') return
      e.preventDefault()
      getSelection()?.selectAllChildren(this.el)
    }
    // 全选时页面上只有一部分，复制整份原文
    this.el.oncopy = (e) => {
      const s = getSelection()
      if (this.shelf.whole || s?.anchorNode !== this.el || s.focusNode !== this.el || s.isCollapsed) return
      e.preventDefault()
      e.clipboardData?.setData('text/plain', this.text)
    }
  }

  set(text: string) {
    this.destroy()
    if (text.length <= BIG) return this.fill(text, outline(text))
    if (!this.text) this.el.dataset.state = '正在排版…'
    this.later ??= () => {}
    const worker = this.worker = new Worker(new URL('./worker.ts', import.meta.url), { type: 'module' })
    worker.onmessage = (e: MessageEvent<Outline>) => { this.destroy(); this.fill(text, e.data) }
    worker.onerror = (e) => { this.destroy(); this.el.dataset.state = `排版出错，可以看源码：${e.message}` }
    worker.postMessage(text)
  }

  focus() { this.el.focus({ preventScroll: true }) }

  /** 只用来回到原处，不是像素 */
  get scroll() { return this.shelf.position }
  set scroll(position: number) { this.when(() => { this.shelf.position = position }) }

  jump(anchor: string) {
    this.when(() => {
      const to = this.anchors.find((a) => a.id === anchor.toLowerCase())
      if (to) this.shelf.show(to.part, (node) => [...node.querySelectorAll<HTMLElement>('[data-anchor]')].find((h) => h.dataset.anchor === to.id))
    })
  }

  /** 不看了，后台没切完的也停掉 */
  destroy() {
    this.worker?.terminate()
    this.worker = undefined
  }

  private when(go: () => void) {
    if (this.later) this.later = go
    else go()
  }

  private fill(text: string, { parts, references, anchors }: Outline) {
    delete this.el.dataset.state
    this.text = text
    this.anchors = anchors
    this.images.clear()
    const ids = new Map<number, string[]>()
    for (const { part, id } of anchors) ids.get(part)?.push(id) ?? ids.set(part, [id])
    this.shelf.set(parts.map((part, i) => ({
      guess: Math.max(part.lines, (part.to - part.from) / 60) * LINE,
      make: () => {
        const node = el('div', `part${i ? '' : ' first'}${part.more ? ' more' : ''}${parts[i + 1]?.more ? ' goes-on' : ''}`)
        node.innerHTML = renderPart(text, part, references)
        this.finish(node, ids.get(i) ?? [])
        return node
      },
    })))
    const go = this.later
    this.later = undefined
    go?.()
  }

  private finish(node: HTMLElement, ids: string[]) {
    node.querySelectorAll<HTMLElement>('h1, h2, h3, h4, h5, h6').forEach((h, i) => { h.dataset.anchor = ids[i] ?? '' })
    for (const a of node.querySelectorAll('a')) a.title ||= decode(a.getAttribute('href') ?? '')
    node.querySelectorAll('li').forEach(checkbox)
    node.querySelectorAll('img').forEach((img) => void this.load(img))
  }

  private follow(href: string) {
    if (href.startsWith('#')) return this.jump(decode(href.slice(1)))
    if (/^https?:/i.test(href)) return this.host.openUrl(href)
    if (/^([a-z][a-z\d+.-]*:|\/\/)/i.test(href)) return
    const { path, anchor } = resolve(this.dir, href)
    this.host.openFile(path, anchor)
  }

  private async load(img: HTMLImageElement) {
    const src = img.dataset.src!
    if (/^(https?|data):/i.test(src)) img.src = src
    else if (src && !/^([a-z][a-z\d+.-]*:|\/\/)/i.test(src)) img.src = await this.image(resolve(this.dir, src).path)
  }

  /** 滚回来时不用再读一遍，只记最近的几张 */
  private image(path: string) {
    const data = this.images.get(path) ?? this.host.image(path).catch(() => '')
    this.images.delete(path)
    this.images.set(path, data)
    if (this.images.size > 20) this.images.delete(this.images.keys().next().value!)
    return data
  }
}

/** `- [x] 事项` 显示成勾选框 */
function checkbox(li: HTMLLIElement) {
  const first = li.firstElementChild?.tagName === 'P' && !li.firstChild?.textContent?.trim() ? li.firstElementChild : li
  const text = first.firstChild
  const m = text instanceof Text ? /^\[([ xX])\]\s/.exec(text.data) : null
  if (!m) return
  ;(text as Text).data = (text as Text).data.slice(m[0].length)
  first.prepend(Object.assign(el('input'), { type: 'checkbox', checked: m[1] !== ' ', disabled: true }))
  li.classList.add('task')
}
