// 标题栏、右下角入口上的那句话。换字时只动变了的那几个字
import { el } from './label'

export class Sign {
  private words = el('span', 'words')
  private text = ''

  constructor(private host: HTMLElement) { host.append(this.words) }

  show(text: string) {
    if (text === this.text) return
    const old = this.text
    let nth = 0
    this.text = text
    this.words.replaceChildren(...[...text].map((c, i) => {
      const s = el('span', c === old[i] ? '' : 'new', c)
      if (c !== old[i]) s.style.animationDelay = `${nth++ * 45}ms`
      return s
    }))
  }

  /** 字到哪儿为止，光丝过了这里才往上走 */
  get right() { return this.host.offsetLeft + this.words.offsetLeft + this.words.offsetWidth }
}
