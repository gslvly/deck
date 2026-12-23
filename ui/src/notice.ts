// 预览里的提示条：一句话加几个按钮
import { el } from './label'

export type Choice = [label: string, run: () => void]

export class Notice {
  readonly el = el('div', 'notice')
  private shown = ''
  private choices: Choice[] = []

  constructor() { this.show() }

  show(text = '', choices: Choice[] = []) {
    this.choices = choices // 字一样，要做的事也可能换了
    // 打字时会反复来，内容没变就不重画
    const key = [text, ...choices.map(([label]) => label)].join('\n')
    if (key === this.shown && text) return
    this.shown = key
    this.el.hidden = !text
    this.el.replaceChildren(el('span', '', text), ...choices.map(([label], i) => {
      const b = el('button', 'key', label)
      b.onclick = () => this.choices[i]![1]()
      return b
    }))
  }
}
