// 屏幕右下角的常驻入口：平时一小条状态，点开是会话列表，有提醒时往上长出卡片
import './base.css'
import './dock.css'
import { System } from '@wailsio/runtime'
import { Bridge, type SessionState } from './bridge'
import { Cards } from './cards'
import { base, dotClass, el, label, running } from './label'

const $ = (id: string) => document.getElementById(id)!
const bridge = new Bridge('dock')
const cards = new Cards($('cards'))
const root = $('dock'), list = $('list'), bar = $('bar')
let sessions: SessionState[] = [], connected = false, showBar = true

document.documentElement.style.setProperty('--max', `${Math.round(screen.availHeight * 0.6)}px`)

function summary(): [dot: string, text: string] {
  const count = (kind: string) => sessions.filter((s) => s.alert?.kind === kind).length
  if (!connected) return ['approval', 'WSL 未连接']
  if (count('approval')) return ['approval', `${count('approval')} 个待审批`]
  if (count('done')) return ['done', `${count('done')} 个已完成`]
  const n = sessions.filter(running).length
  return n ? ['busy', `${n} 个在运行`] : ['', 'Deck']
}

function row(s: SessionState) {
  const r = el('button', 'item')
  r.append(el('span', dotClass(s)), el('span', 'name', label(s)), el('span', 'dir', running(s) ? base(s.cwd) : ''))
  r.title = s.cwd
  r.onclick = () => { list.hidden = true; bridge.send('dock:open', { sid: s.sid }); render() }
  return r
}

function render() {
  cards.sync(sessions)
  const [dot, text] = summary()
  bar.hidden = !showBar
  bar.querySelector('.dot')!.className = `dot ${dot}`
  bar.querySelector('.text')!.textContent = text
  if (!showBar) list.hidden = true
  if (!list.hidden) {
    const action = (name: string, m: string) => {
      const b = el('button', 'item action', name)
      b.onclick = () => { list.hidden = true; bridge.send(m); render() }
      return b
    }
    list.replaceChildren(...sessions.map(row), action('打开 Deck', 'dock:show'), action('新终端', 'dock:new'))
  }
  root.classList.toggle('wide', cards.size > 0 || !list.hidden)
  fit()
}

/** 窗口大小跟着内容走。直接量，不用 ResizeObserver：窗口藏着时它不触发 */
let sent = ''
function fit() {
  const r = root.getBoundingClientRect()
  const size = { w: Math.ceil(r.width), h: Math.ceil(r.height) }
  if (!size.h) size.w = 0
  if (JSON.stringify(size) === sent) return
  sent = JSON.stringify(size)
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
bar.onclick = () => { if (dragged) return; list.hidden = !list.hidden; render() }

cards.onAction = (sid, a, text) => {
  if (a === 'open' || a === 'dismiss') bridge.send(`dock:${a}`, { sid })
  else bridge.send('dock:answer', { sid, action: a, text })
}
cards.onReply = () => bridge.send('dock:focus')
cards.onLayout = fit
addEventListener('contextmenu', (e) => e.preventDefault())
bridge.on('state', (s) => { sessions = s.sessions; connected = s.connected; showBar = s.bar; render() })
