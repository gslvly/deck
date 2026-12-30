// 提醒卡片：待审批可允许 / 拒绝 / 回复，已完成可回复，8 秒后自己收起；秘书说的话一直留着；信任文件夹、连服务器的只能在这里点。只报告用户点了什么
import type { Alert, Door, Machine, SessionState } from './bridge'
import { pick } from './cards-pick'
import { doorCard } from './door-card'
import { icon, iconButton, type IconName } from './icons'
import { base, el, label } from './label'
import { lamp, light } from './lamp'
import { setLook } from './machine/look'
import { machineTag } from './machine/tag'
import { scatter } from './light/dust'
import type { Point } from './light/route'

export type Action = 'open' | 'dismiss' | 'approve' | 'deny' | 'reply'

const DONE_MS = 8000
const LEAVE_MS = 440 // 光点飞完要这么久，窗口等它走完再缩

/** Claude 补来的通知只有这两句笼统的话，没说是什么事 */
const VAGUE: Record<string, string> = { 'Claude needs your permission': '有事要你确认', 'Claude Code needs your input': '有张表要你填' }

/** 要执行的内容；改文件时去掉的和加上的分开颜色 */
function code({ tool, detail = '' }: Alert) {
  const box = el('div', 'code'), diff: Record<string, string> = { '-': 'del', '+': 'add' }
  box.append(...detail.split('\n').map((line) => el('div', line.startsWith('⋯') ? 'more' : tool === 'Edit' ? diff[line[0]!] : '', line)))
  return box
}

interface Card { key: string; el: HTMLElement; dot?: HTMLElement; /** 标明是哪台机器 */ from: HTMLElement; shown: string; timer?: number; stop?: () => void }

/** 标上是哪台。没变就不碰，徽记不用重画 */
function mark(card: Card, look: number, m?: Machine) {
  setLook(card.el, look)
  const now = m ? `${m.label} ${m.look} ${m.state}` : ''
  if (now === card.shown) return
  card.shown = now
  card.from.hidden = !m
  card.from.replaceChildren(...(m ? [machineTag(m)] : []))
}

export class Cards {
  onAction = (_sid: number, _a: Action, _text?: string) => {}
  /** 点了连接哪台服务器的卡片 */
  onDoor = (_n: number, _yes: boolean) => {}
  /** 要打字了，窗口得拿到键盘焦点 */
  onReply = () => {}
  /** 内容高度可能变了 */
  onLayout = () => {}
  private cards = new Map<number, Card>()
  /** 用户自己收起的，不用化成光点 */
  private dismissed = new Set<number>()

  /** home 给出处理完的卡片飞去哪 */
  constructor(private host: HTMLElement, private home: () => Point) {}

  /** 正在滑出去的也算，窗口要等它走完再缩 */
  get size() { return this.host.childElementCount }

  /** 对齐到最新状态；没变的卡片只管灯和标记，别的不动，免得打断正在写的回复。只有一台机器时不标 */
  sync(list: SessionState[], machines: Machine[], doors: Door[] = []) {
    const wanted = pick(list, machines, doors, (id) => !!this.cards.get(id)?.el.querySelector('input'))
    const ids = new Set(wanted.map((w) => w.id))
    for (const id of this.cards.keys()) if (!ids.has(id)) this.leave(id)
    for (const w of wanted) {
      const s = 'session' in w ? w.session : undefined, at = 'door' in w ? w.door.at : (w.session.at ?? '')
      const key = JSON.stringify('door' in w ? w.door : w.session.alert), old = this.cards.get(w.id)
      const machine = machines.length > 1 || s?.alert!.subtype === 'trust' ? machines.find((m) => m.id === at) : undefined
      const look = s?.look ?? machine?.look ?? 0
      if (old?.key === key) { if (s) light(old.dot!, s); mark(old, look, machine); continue }
      const from = el('div', 'from'), dot = s && lamp(s)
      const card: Card = { key, el: 'door' in w ? doorCard(w.door, from, (yes) => this.onDoor(w.door.n, yes)) : this.build(w.session, dot!, from), dot, from, shown: '-' }
      mark(card, look, machine)
      this.remove(w.id)
      this.cards.set(w.id, card)
      this.host.append(card.el)
      if (s?.alert!.kind === 'done' && s.role !== 'secretary') this.expire(w.id, card)
    }
  }

  /** 化成光点飞走再移除。用计时器而不是等动画结束：窗口被挡住时动画会停 */
  private leave(sid: number) {
    const c = this.cards.get(sid)!
    clearTimeout(c.timer)
    this.cards.delete(sid)
    c.el.inert = true
    if (!this.dismissed.delete(sid)) void scatter(c.el, { to: this.home(), color: getComputedStyle(c.el).getPropertyValue('--k'), ms: LEAVE_MS, count: 420 })
    c.el.classList.add('leave')
    setTimeout(() => { c.el.remove(); this.onLayout() }, LEAVE_MS)
  }

  private remove(sid: number) {
    const c = this.cards.get(sid)
    clearTimeout(c?.timer)
    c?.el.remove()
    this.cards.delete(sid)
  }

  /** 鼠标放在上面或正在回复时不收 */
  private expire(sid: number, card: Card) {
    const life = el('div', 'life')
    life.style.animationDuration = `${DONE_MS}ms`
    const start = () => { card.timer = setTimeout(() => this.dismiss(sid), DONE_MS); card.el.append(life) }
    const stop = () => { clearTimeout(card.timer); life.remove() }
    card.stop = stop
    card.el.onmouseenter = stop
    card.el.onmouseleave = () => { stop(); if (!card.el.querySelector('input')) start() }
    start()
  }

  private dismiss(sid: number) {
    this.dismissed.add(sid)
    this.onAction(sid, 'dismiss')
  }

  private build(s: SessionState, dot: HTMLElement, from: HTMLElement) {
    const a = s.alert!, approval = a.kind === 'approval'
    // 看得清在批什么才给「允许」。提问、计划、同时来的几件事不是同意不同意，只能去终端里选
    const trust = a.subtype === 'trust', decidable = approval && !trust && !!a.detail && a.subtype !== 'elicitation'
    const boss = s.role === 'secretary'
    const card = el('div', `card ${a.kind}${boss ? ' boss' : ''}`)
    const x = iconButton('close', '收起', { className: 'close' })
    x.onclick = () => this.dismiss(s.sid)
    const row = el('div', 'row')
    /** 最可能按的那个一直带字，别的平时只有图标 */
    const button = (picture: IconName, text: string, fn: () => void, main = false, plain = false) => {
      const b = plain ? el('button', 'key', text) : main ? el('button', 'key ok') : iconButton(picture, text, { say: true })
      if (main) b.append(icon(picture), el('span', '', text))
      b.onclick = fn
      row.append(b)
    }
    if (trust) {
      button('check', '信任并开始', () => this.onAction(s.sid, 'approve'), true)
      button('deny', '不信任', () => this.onAction(s.sid, 'deny'), false, true)
    }
    if (decidable) {
      button('check', '允许', () => this.onAction(s.sid, 'approve'), true)
      button('deny', '拒绝', () => this.onAction(s.sid, 'deny'))
    }
    if (decidable || !approval) button('reply', '回复', () => this.reply(s.sid, card, row))
    if (!trust) button('open', '查看', () => this.onAction(s.sid, 'open'), approval && !decidable)
    const what = trust ? '信任文件夹' : approval ? '待审批' : boss ? '' : '已完成', name = trust && !boss ? base(a.dir ?? s.cwd) : label(s)
    card.append(dot, ...(trust ? [] : [x]), el('h3', '', [what, name].filter(Boolean).join(' · ')), from)
    if (s.role === 'worker' && !trust) card.append(el('span', 'by', '秘书派的'))
    if (a.message) card.append(el('p', '', VAGUE[a.message] ?? a.message))
    if (approval) card.append(a.detail ? code(a) : el('p', 'hint', '具体内容去终端里看'))
    card.append(row)
    return card
  }

  private reply(sid: number, card: HTMLElement, row: HTMLElement) {
    const input = el('input')
    input.placeholder = card.classList.contains('boss') ? '回复秘书，它忙着的话等它停下来再交给它' : '回车发送，Esc 取消'
    input.onpointerdown = () => this.onReply() // 切走再点回来，也要重新拿焦点
    input.onkeydown = (e) => {
      if (e.isComposing) return
      if (e.key === 'Enter' && input.value.trim()) this.onAction(sid, 'reply', input.value.trim())
      if (e.key === 'Escape') { input.remove(); row.hidden = false; this.onLayout() }
    }
    this.cards.get(sid)?.stop?.()
    row.hidden = true
    card.append(input)
    this.onLayout()
    this.onReply()
    input.focus()
  }
}
