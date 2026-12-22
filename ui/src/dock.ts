// 屏幕右下角的常驻入口：平时一小条状态，点开是会话列表，有提醒时往上长出卡片
import './base.css'
import './dock.css'
import { System } from '@wailsio/runtime'
import { Bridge, type SessionState } from './bridge'
import { Cards } from './cards'
import { base, dotClass, el, label, running } from './label'
import { Matrix, type State } from './matrix'

const $ = (id: string) => document.getElementById(id)!
const bridge = new Bridge('dock')
const cards = new Cards($('cards'))
const root = $('dock'), list = $('list'), bar = $('bar'), barText = bar.querySelector<HTMLElement>('.text')!
const matrix = new Matrix(bar.querySelector('canvas')!)
let sessions: SessionState[] = [], connected = false, showBar = true
let opening = false // 列表刚点开，这一次要逐行出现

document.documentElement.style.setProperty('--max', `${Math.round(screen.availHeight * 0.6)}px`)

function summary(): [state: State, text: string] {
  const count = (kind: string) => sessions.filter((s) => s.alert?.kind === kind).length
  if (!connected) return ['off', 'WSL 未连接']
  if (count('approval')) return ['approval', `${count('approval')} 个待审批`]
  if (count('done')) return ['done', `${count('done')} 个已完成`]
  const n = sessions.filter(running).length
  return n ? ['busy', `${n} 个在运行`] : ['idle', 'Deck']
}

function row(s: SessionState) {
  const r = el('button', 'item')
  const dot = el('span', dotClass(s))
  dot.style.animationDelay = `${-(performance.now() % 1060)}ms` // 列表会重建，接着原来的节拍闪
  r.append(dot, el('span', 'name', label(s)), el('span', 'dir', running(s) ? base(s.cwd) : ''))
  r.title = s.cwd
  r.onclick = () => { list.hidden = true; bridge.send('dock:open', { sid: s.sid }); render() }
  return r
}

/** 换文字时像终端那样逐个字打出来，光标块先到、字后到 */
function setText(text: string) {
  if (barText.textContent === text) return
  barText.replaceChildren(...[...text].map((c, i) => {
    const s = el('span', '', c)
    s.style.animationDelay = `${i * 40}ms`
    return s
  }))
}

let waiting = 0 // 有几个会话在等，变多了就荡一圈光
function render() {
  cards.sync(sessions)
  const [state, text] = summary()
  root.dataset.state = state
  bar.hidden = !showBar
  setText(text)
  matrix.set(state, sessions.filter(running).length)
  const n = sessions.filter((s) => s.alert).length
  if (n > waiting) matrix.burst()
  waiting = n
  if (!showBar) list.hidden = true
  if (!list.hidden) {
    const action = (name: string, m: string) => {
      const b = el('button', 'item action', name)
      b.onclick = () => { list.hidden = true; bridge.send(m); render() }
      return b
    }
    const rows = [...sessions.map(row), action('打开 Deck', 'dock:show'), action('新终端', 'dock:new')]
    if (opening) rows.forEach((r, i) => { r.classList.add('enter'); r.style.animationDelay = `${Math.min(rows.length - 1 - i, 10) * 30}ms` })
    list.replaceChildren(...rows)
  }
  opening = false
  fit()
}

/** 窗口大小跟着内容走。直接量，不用 ResizeObserver：窗口藏着时它不触发 */
let sent = ''
function fit() {
  root.classList.toggle('wide', cards.size > 0 || !list.hidden)
  const r = root.getBoundingClientRect()
  const size = { w: Math.ceil(r.width), h: Math.ceil(r.height) }
  if (!size.h) size.w = 0
  if (JSON.stringify(size) === sent) return
  sent = JSON.stringify(size)
  if (showBar) matrix.resize(bar.clientWidth)
  bridge.send('dock:size', size)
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
bar.addEventListener('pointermove', (e) => matrix.hover(...at(e)))
bar.onpointerleave = () => matrix.hover()
const at = (e: MouseEvent): [number, number] => { const r = bar.getBoundingClientRect(); return [e.clientX - r.left, e.clientY - r.top] }
bar.onclick = (e) => { if (dragged) return; matrix.burst(...at(e)); list.hidden = !list.hidden; opening = !list.hidden; render() }

cards.onAction = (sid, a, text) => {
  if (a === 'open' || a === 'dismiss') bridge.send(`dock:${a}`, { sid })
  else bridge.send('dock:answer', { sid, action: a, text })
}
cards.onReply = () => bridge.send('dock:focus')
cards.onLayout = fit
addEventListener('contextmenu', (e) => e.preventDefault())
bridge.on('state', (s) => { sessions = s.sessions; connected = s.connected; showBar = s.bar; render() })
