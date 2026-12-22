// 提醒卡片：待审批可允许 / 拒绝 / 回复，已完成可回复，8 秒后自己收起。只报告用户点了什么
import type { SessionState } from './bridge'
import { el, label } from './label'

export type Action = 'open' | 'dismiss' | 'approve' | 'deny' | 'reply'

const DONE_MS = 8000

interface Card { key: string; el: HTMLElement; timer?: number }

export class Cards {
  onAction = (_sid: number, _a: Action, _text?: string) => {}
  /** 要打字了，窗口得拿到键盘焦点 */
  onReply = () => {}
  /** 内容高度可能变了 */
  onLayout = () => {}
  private cards = new Map<number, Card>()

  constructor(private host: HTMLElement) {}

  get size() { return this.cards.size }

  /** 对齐到最新状态；没变的卡片不动，免得打断正在写的回复 */
  sync(list: SessionState[]) {
    const wanted = new Map(list.filter((s) => s.card && s.alert).map((s) => [s.sid, s]))
    for (const sid of this.cards.keys()) if (!wanted.has(sid)) this.remove(sid)
    for (const [sid, s] of wanted) {
      const key = JSON.stringify(s.alert)
      if (this.cards.get(sid)?.key === key) continue
      this.remove(sid)
      const card: Card = { key, el: this.build(s) }
      this.cards.set(sid, card)
      this.host.append(card.el)
      if (s.alert!.kind === 'done') this.expire(sid, card)
    }
  }

  private remove(sid: number) {
    const c = this.cards.get(sid)
    clearTimeout(c?.timer)
    c?.el.remove()
    this.cards.delete(sid)
  }

  /** 鼠标放在上面或正在回复时不收 */
  private expire(sid: number, card: Card) {
    const start = () => { card.timer = setTimeout(() => this.onAction(sid, 'dismiss'), DONE_MS) }
    const stop = () => clearTimeout(card.timer)
    card.el.onmouseenter = stop
    card.el.onmouseleave = () => { stop(); if (!card.el.querySelector('input')) start() }
    start()
  }

  private build(s: SessionState) {
    const a = s.alert!
    const approval = a.kind === 'approval'
    const permission = approval && a.subtype !== 'elicitation_dialog'
    const card = el('div', `card ${a.kind}`)
    const x = el('button', 'close', '×')
    x.title = '收起'
    x.onclick = () => this.onAction(s.sid, 'dismiss')
    const row = el('div', 'row')
    const button = (text: string, fn: () => void, cls = '') => {
      const b = el('button', cls, text)
      b.onclick = fn
      row.append(b)
    }
    if (permission) {
      button('允许', () => this.onAction(s.sid, 'approve'), 'ok')
      button('拒绝', () => this.onAction(s.sid, 'deny'))
    }
    if (permission || !approval) button('回复', () => this.reply(s.sid, card, row))
    button('查看', () => this.onAction(s.sid, 'open'))
    card.append(x, el('h3', '', `${approval ? '待审批' : '已完成'} · ${label(s)}`),
      el('p', '', [a.tool, a.detail || a.message].filter(Boolean).join('：')), row)
    return card
  }

  private reply(sid: number, card: HTMLElement, row: HTMLElement) {
    const input = el('input')
    input.placeholder = '回车发送，Esc 取消'
    input.onpointerdown = () => this.onReply() // 切走再点回来，也要重新拿焦点
    input.onkeydown = (e) => {
      if (e.isComposing) return
      if (e.key === 'Enter' && input.value.trim()) this.onAction(sid, 'reply', input.value.trim())
      if (e.key === 'Escape') { input.remove(); row.hidden = false; this.onLayout() }
    }
    clearTimeout(this.cards.get(sid)?.timer)
    row.hidden = true
    card.append(input)
    this.onLayout()
    this.onReply()
    input.focus()
  }
}
