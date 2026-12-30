// 屏幕右下角的常驻入口：平时一小条状态，点开是会话列表，有提醒时往上长出卡片
import './base.css'
import './dock.css'
import './machine/machine.css'
import { System } from '@wailsio/runtime'
import { Bridge, type Door, type Machine, type SessionState } from './bridge'
import { Cards } from './cards'
import { DockLight, MARK } from './dock-light'
import { icon } from './icons'
import { base, el, label, occupied, urgent } from './label'
import { lamp } from './lamp'
import { hideLost } from './light/lost'
import { threadsOf } from './light/weave'
import { setLook } from './machine/look'
import { machineTag } from './machine/tag'
import { Sign } from './sign'
import { BOOTING, summary } from './summary'
import { Unfold } from './unfold'

const $ = (id: string) => document.getElementById(id)!
hideLost(document)
const bridge = new Bridge('dock')
const root = $('dock'), list = $('list'), bar = $('bar')
const sign = new Sign(bar), light = new DockLight(bar, () => sign.right)
/** 处理完的卡片化成光点，飞进那个圈里 */
const cards = new Cards($('cards'), () => { const r = bar.getBoundingClientRect(); light.glow(); return { x: r.left + MARK.x, y: r.top + MARK.y } })
let sessions: SessionState[] = [], machines: Machine[] = [], doors: Door[] = [], current = '', showBar = true
/** 列表里各台的标记，没变就用原来的，徽记不会闪 */
const tags = new Map<string, { key: string; el: HTMLElement }>()
let open = false // 列表开着
let opening = false // 列表刚点开，这一次要逐行出现
let closing: number | undefined // 列表正在淡出

const unfold = new Unfold(root, () => [...$('cards').children] as HTMLElement[], (size, moving) => { light.stretch(size.w, moving); bridge.send('dock:size', size) })

document.documentElement.style.setProperty('--max', `${Math.round(screen.availHeight * 0.6)}px`)

function row(s: SessionState) {
  const r = el('button', 'item')
  r.append(lamp(s), el('span', 'name', label(s)), el('span', 'dir', occupied(s) ? base(s.cwd) : ''))
  r.title = s.cwd
  r.onclick = () => { close(); bridge.send('dock:open', { sid: s.sid }); render() }
  return r
}

/** 固定在最上面的「秘书」，没开着也列着，点了由主窗口去开 */
function secretary(s?: SessionState) {
  const r = el('button', 'item boss')
  const lit = !!s && (s.run || !!s.alert)
  r.append(lit ? lamp(s) : icon('secretary'), el('span', 'name', '秘书'), el('span', 'dir', s?.held ? `${s.held} 句回复等着交给它` : ''))
  r.title = '有事和它说一声，它派人去各个仓库办，办完来汇报'
  r.onclick = () => { close(); bridge.send('dock:secretary'); render() }
  return r
}

/** 一个终端都没列时，从这里回主窗口 */
function home() {
  const r = el('button', 'item home')
  r.append(icon('terminal'), el('span', 'name', '打开 Deck'))
  r.onclick = () => { close(); bridge.send('dock:open'); render() }
  return r
}

/** 一台机器的会话，空终端不算。没有会话的不列；只有一台时不标是哪台 */
function group(m: Machine, rows: HTMLElement[]) {
  const box = el('div', 'group'), key = `${m.label} ${m.look} ${m.state}`
  let tag = tags.get(m.id)
  if (tag?.key !== key) tags.set(m.id, tag = { key, el: machineTag(m, 22) })
  setLook(box, m.look)
  tag.el.classList.toggle('enter', opening)
  tag.el.style.animationDelay = rows[0]!.style.animationDelay // 和它下面第一行一起出现
  box.append(tag.el, ...rows)
  return box
}

function render() {
  cards.sync(sessions, machines, doors)
  const alone = machines.length < 2, here = machines.find((m) => m.id === current) ?? machines[0]
  const live = sessions.filter((s) => machines.find((m) => m.id === (s.at ?? ''))?.state === 'on')
  const now = here ? summary(live, here, alone, doors.length) : BOOTING
  root.dataset.state = now.state
  const lit = urgent(live)
  root.classList.toggle('quiet', lit.startsWith('approval') || !doors.length ? lit.endsWith('quiet') : true)
  bar.hidden = !showBar
  bar.ariaLabel = now.text
  sign.show(now.text)
  light.show(threadsOf(live), now.state !== 'off', alone ? undefined : here?.look)
  if (!showBar) { close(); list.hidden = true }
  if (open) {
    const boss = secretary(sessions.find((s) => s.role === 'secretary'))
    const items = sessions.filter((s) => s.role !== 'secretary' && !s.empty).map((s) => [s, row(s)] as const), rows = items.length ? items.map(([, r]) => r) : [home()]
    if (opening) [boss, ...rows].forEach((r, i) => { r.classList.add('enter'); r.style.animationDelay = `${Math.min(rows.length - i, 10) * 30}ms` })
    const groups = machines.flatMap((m) => { const mine = items.filter(([s]) => (s.at ?? '') === m.id).map(([, r]) => r); return mine.length ? [group(m, mine)] : [] })
    list.replaceChildren(boss, ...(alone || !items.length ? rows : groups))
  }
  opening = false
  fit()
}

/** 收起列表：字先淡出去，外框同时收拢 */
function close() {
  if (!open) return
  open = false
  list.classList.add('leaving')
  closing = setTimeout(() => { list.hidden = true }, 200)
}

function toggle() {
  if (open) return close()
  clearTimeout(closing)
  list.classList.remove('leaving')
  list.hidden = false
  open = opening = true
}

/** 面板大小跟着内容走。直接量，不用 ResizeObserver：窗口藏着时它不触发 */
function fit() {
  root.classList.toggle('wide', cards.size > 0 || open)
  const box = $('cards')
  box.classList.toggle('long', box.scrollHeight > box.clientHeight)
  unfold.fit()
}

// 按住小条拖动可以挪位置。移动超过 4 像素才算拖，手抖一下仍然是点击
let press: { x: number; y: number } | undefined, dragged = false
bar.onpointerdown = (e) => { if (e.button === 0) { press = { x: e.screenX, y: e.screenY }; dragged = false } }
bar.onpointermove = (e) => {
  if (!press || !(e.buttons & 1) || Math.hypot(e.screenX - press.x, e.screenY - press.y) < 4) return
  press = undefined
  dragged = true
  System.invoke('wails:drag')
}
bar.addEventListener('pointermove', (e) => light.touch(...at(e)))
bar.onpointerleave = () => light.touch()
const at = (e: MouseEvent): [number, number] => { const r = bar.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top] }
bar.onclick = () => {
  if (dragged) return
  light.glow()
  toggle()
  render()
}

cards.onAction = (sid, a, text) => {
  if (a === 'open' || a === 'dismiss') bridge.send(`dock:${a}`, { sid })
  else bridge.send('dock:answer', { sid, action: a, text })
}
cards.onDoor = (n, yes) => bridge.send('dock:door', { job: n, action: yes ? 'approve' : 'deny' })
cards.onReply = () => bridge.send('dock:focus')
cards.onLayout = fit
addEventListener('contextmenu', (e) => e.preventDefault())
bridge.on('state', (s) => { sessions = s.sessions; machines = s.machines; doors = s.doors ?? []; current = s.current; showBar = s.bar; render() })
