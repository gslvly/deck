// 把 Markdown 渲染成网页。文件可能是别人写的，里面的 HTML 一律当文字显示，不能让它在这个页面里执行
import MarkdownIt from 'markdown-it'
import { el } from './label'

export interface MarkdownHost {
  /** 本地图片，返回能放进 src 的地址 */
  image(path: string): Promise<string>
  openFile(path: string, anchor: string): void
  openUrl(url: string): void
}

const md = new MarkdownIt({ html: true, linkify: true })
md.linkify.set({ fuzzyLink: false }) // 不然 README.md 会被当成网址
const { escapeHtml } = md.utils
const html = (s: string) => (/^\s*<!--[\s\S]*-->\s*$/.test(s) ? '' : /^<br\s*\/?>$/i.test(s) ? '<br>' : escapeHtml(s))
md.renderer.rules.html_inline = (tokens, i) => html(tokens[i]!.content)
md.renderer.rules.html_block = (tokens, i) => { const s = html(tokens[i]!.content); return s && `<p>${s}</p>` }
// 先不给 src，免得浏览器自己去找
md.renderer.rules.image = (tokens, i) => {
  const t = tokens[i]!
  return `<img data-src="${escapeHtml(String(t.attrGet('src') ?? ''))}" alt="${escapeHtml(t.content)}" title="${escapeHtml(String(t.attrGet('title') ?? ''))}">`
}

const slug = (s: string) => s.trim().toLowerCase().replace(/[^\p{L}\p{N}\p{M}_\- ]/gu, '').replace(/ /g, '-')
const decode = (s: string) => { try { return decodeURIComponent(s) } catch { return s } }

/** 相对 dir 的链接指向哪个文件、哪个标题 */
function resolve(dir: string, href: string) {
  const u = new URL(href, `file://${dir.split('/').map(encodeURIComponent).join('/')}/`)
  return { path: decode(u.pathname), anchor: decode(u.hash.slice(1)) }
}

export class MarkdownView {
  readonly el = el('div', 'markdown')

  constructor(private dir: string, private host: MarkdownHost) {
    this.el.tabIndex = -1 // 点了之后能按 Esc 关、能复制
    // 任何链接都不能让这个页面自己跳走
    this.el.onclick = this.el.onauxclick = (e) => {
      const a = (e.target as Element).closest('a')
      if (!a) return
      e.preventDefault()
      if (e.button < 2) this.follow(a.getAttribute('href') ?? '')
    }
  }

  set(text: string) {
    const { scrollTop } = this.el
    this.el.innerHTML = md.render(text)
    const seen = new Map<string, number>()
    for (const h of this.el.querySelectorAll<HTMLElement>('h1, h2, h3, h4, h5, h6')) {
      const id = slug(h.textContent!), n = seen.get(id) ?? 0
      seen.set(id, n + 1)
      h.dataset.anchor = n ? `${id}-${n}` : id
    }
    for (const a of this.el.querySelectorAll('a')) a.title ||= decode(a.getAttribute('href') ?? '')
    this.el.querySelectorAll('li').forEach(checkbox)
    this.el.querySelectorAll('img').forEach((img) => void this.load(img))
    this.el.scrollTop = scrollTop
  }

  focus() { this.el.focus({ preventScroll: true }) }
  get scroll() { return this.el.scrollTop }
  set scroll(y: number) { this.el.scrollTop = y }

  jump(anchor: string) {
    const to = [...this.el.querySelectorAll<HTMLElement>('[data-anchor]')].find((h) => h.dataset.anchor === anchor.toLowerCase())
    to?.scrollIntoView({ block: 'start' })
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
    else if (src && !/^([a-z][a-z\d+.-]*:|\/\/)/i.test(src)) img.src = await this.host.image(resolve(this.dir, src).path).catch(() => '')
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
