// 屏幕右下角的常驻入口：平时一小条状态，点开是会话列表，有提醒时往上长出卡片
import './base.css'
import './dock.css'
import { System } from '@wailsio/runtime'
import { Bridge, type SessionState } from './bridge'
import { Cards } from './cards'
import { DockLight, MARK } from './dock-light'
import { icon, type IconName } from './icons'
import { base, el, label, occupied, urgent } from './label'
import { lamp } from './lamp'
import { threadsOf } from './light/weave'
import { Sign } from './sign'
import { shorten, summary } from './summary'
import { Unfold } from './unfold'

const $ = (id: string) => document.getElementById(id)!
const bridge = new Bridge('dock')
const root = $('dock'), list = $('list'), bar = $('bar')
const sign = new Sign(bar), light = new DockLight(bar, () => sign.right)
/** 处理完的卡片化成光点，飞进那个圈里 */
const cards = new Cards($('cards'), () => { const r = bar.getBoundingClientRect(); light.glow(); return { x: r.left + MARK.x, y: r.top + MARK.y } })
let sessions: SessionState[] = [], connected = false, showBar = true, host = ''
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

function render() {
  cards.sync(sessions)
  const now = summary(sessions, connected, host)
  root.dataset.state = now.state
  root.classList.toggle('quiet', urgent(sessions).endsWith('quiet'))
  bar.hidden = !showBar
  // 连着几台服务器就有几个入口，说清楚是哪台的
  const words = host && ['approval', 'done', 'busy'].includes(now.state) ? `${shorten(host)} ${now.text}` : now.text
  bar.ariaLabel = words
  sign.show(words)
  light.show(threadsOf(sessions), connected)
  if (!showBar) { close(); list.hidden = true }
  if (open) {
    const action = (name: string, m: string, picture: IconName) => {
      const b = el('button', 'item action')
      b.append(icon(picture), el('span', '', name))
      b.onclick = () => { close(); bridge.send(m); render() }
      return b
    }
    const rows = [...sessions.map(row), action('打开 Deck', 'dock:show', 'open'), action('新终端', 'dock:new', 'add')]
    if (opening) rows.forEach((r, i) => { r.classList.add('enter'); r.style.animationDelay = `${Math.min(rows.length - 1 - i, 10) * 30}ms` })
    list.replaceChildren(...rows)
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
bar.onclick = () => { if (dragged) return; light.glow(); toggle(); render() }

cards.onAction = (sid, a, text) => {
  if (a === 'open' || a === 'dismiss') bridge.send(`dock:${a}`, { sid })
  else bridge.send('dock:answer', { sid, action: a, text })
}
cards.onReply = () => bridge.send('dock:focus')
cards.onLayout = fit
addEventListener('contextmenu', (e) => e.preventDefault())
bridge.on('state', (s) => { sessions = s.sessions; connected = s.connected; showBar = s.bar; host = s.host ?? ''; render() })
