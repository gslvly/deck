import { Browser } from '@wailsio/runtime'
import './base.css'
import './top.css'
import './style.css'
import './sidebar.css'
import './preview.css'
import './places.css'
import './machine/machine.css'
import { AddWorkspace, type Target } from './add-workspace'
import { Bridge } from './bridge'
import type { MenuItem } from './context-menu'
import { ask, tell } from './dialog'
import { Entrance } from './entrance'
import { EmptyScreen } from './empty'
import { FileOps } from './file-ops'
import { FilePreview } from './file-preview'
import { Fleet } from './fleet'
import { Jobs } from './jobs'
import { base, el, SECRETARY } from './label'
import { hideLost } from './light/lost'
import { setLook } from './machine/look'
import { machineTag } from './machine/tag'
import { ModeSwitch } from './mode-switch'
import { MAC, tabCommand } from './platform'
import { Places } from './places'
import { SecretaryEntry } from './secretary'
import { runSelfTest } from './selftest'
import type { Station } from './station'
import { BOOTING, summary } from './summary'
import { TabStrip } from './tab-strip'
import { TitleBar } from './title-bar'
import { TreeLight } from './tree-light'

const $ = (id: string) => document.getElementById(id)!
document.documentElement.classList.toggle('mac', MAC)
hideLost(document)
const bridge = new Bridge('main')
/** 秘书开着没有。要在 fleet 之前接上，它一收到就会重新显示 */
let assistant = { on: false, why: '' }
/** 几台服务器在等用户点连接 */
let doors = 0
bridge.on('state', (e) => { assistant = e.secretary ?? assistant; doors = e.doors?.length ?? 0 })
const terms = $('terms'), offline = $('offline')
const tabs = new TabStrip($('tabs')), titleBar = new TitleBar($('top'), $('sign'), tabs, terms)
const trees = el('div'), agents = el('div')
$('trees').append(trees)
$('agents').append(agents)
const fleet: Fleet = new Fleet(bridge, { trees, agents, terms, tabs }, (f) => {
  f.onCreate = wire
  f.onBoot = async (s) => { for (const o of wanting.filter((o) => (o.at ?? '') === s.id)) { wanting.splice(wanting.indexOf(o), 1); await openPath(s, o.path) } }
  f.onReady = (s) => { if (shell.selftest && !s.id) void runSelfTest(shell.selftest, bridge, fleet, shell.started, (path) => addWorkspace(s, path)) }
  f.onChange = () => refresh()
  f.onOutput = (sid, size) => titleBar.feed(sid, size)
  f.onGone = (s) => { ops.keys.release(); preview.lost(s.id); adder.lost(s.id) }
})
const preview = new FilePreview((url) => void Browser.OpenURL(url))
$('body').append(preview.el)
const ops = new FileOps(bridge, fleet, $('trees'), terms)
const jobs = new Jobs(bridge, { name: (id) => fleet.get(id)?.machine.label || '本机', look: (id) => fleet.get(id)?.machine.look ?? 0 })
$('place').before(jobs.el)
const places = new Places($('place'), bridge, fleet)
const adder = new AddWorkspace(() => target(fleet.current), () => fleet.focus())
const secretary = new SecretaryEntry($('secretary'))
const modes = new ModeSwitch(), head = el('div', 'head')
head.append(modes.el, adder.el)
$('sidebar').prepend(head)
new TreeLight($('trees'))
const empty = new EmptyScreen($('empty'), () => (paused(fleet.current) ? reconnect(fleet.current) : watching() ? void openSecretary() : newTerminal()))
const lonely = el('p', '', '没有正在运行的智能体。在终端里运行 claude、codex 等，就会列在这里。')
let shell = { selftest: '', started: 0 }, showAgents = false
/** 从外面打开的文件夹，那台还没连上，先留着 */
const wanting: { at?: string; path: string }[] = []

/** 往一台上添加工作台要用到的 */
const target = (s: Station): Target => ({
  id: s.id,
  complete: (prefix) => s.reach.line.call('complete', { prefix }),
  add: (path) => addWorkspace(s, path),
  tag: () => (fleet.alone ? undefined : machineTag(s.machine)),
})

async function addWorkspace(s: Station, path: string) {
  const ws = await s.reach.line.call<string>('shell:add', { path })
  fleet.fold(s, false)
  show(s, ws)
}

/** 从外面打开的（命令行、再次启动）：打不开时在添加框里说明原因 */
const openPath = (s: Station, path: string) => addWorkspace(s, path).catch((e: Error) => adder.open(target(s), path, e.message))

/** 切到一个工作台并展开 */
function show(s: Station, ws: string) {
  ops.keys.release()
  fleet.show(s, ws)
}

function newTerminal() {
  if (watching()) return // 秘书只有一个
  ops.keys.release()
  const { current } = fleet
  if (current.sessions.workspace) void current.sessions.openHere()
  else adder.open(target(current))
}

function activate(sid: number) {
  ops.keys.release()
  fleet.activate(sid)
}

/** 正在看秘书 */
const watching = () => fleet.current.sessions.workspace === SECRETARY

/** 秘书的终端由外壳开，开好了会自己出现在页面上 */
async function openSecretary(fresh = false) {
  const { offsetWidth: w, offsetHeight: h } = terms
  const size = fleet.current.sessions.list[0]?.view.term ?? { cols: Math.max(40, Math.floor(w / 8.5)), rows: Math.max(10, Math.floor(h / 18)) }
  await bridge.call('shell:secretary', { cols: size.cols, rows: size.rows, fresh }).catch((e: Error) => tell('秘书没打开', e.message))
}
function showSecretary() {
  ops.keys.release()
  fleet.showSecretary()
}
secretary.onOpen = showSecretary
secretary.onFresh = async () => {
  if (!await ask({ title: '和秘书开新对话吗？', detail: '原来的对话不再接着聊。派出去的活不受影响。', yes: '新对话' })) return
  await openSecretary(true)
  showSecretary()
}

/** 接上一台机器的侧栏、会话 */
function wire(s: Station) {
  const { sessions, sidebar, agentList } = s
  sessions.onActivate = () => { view(); refresh() }
  sessions.onSecretary = () => { if (!assistant.on) void openSecretary() }
  // 终端自己发的应答（焦点、光标位置）以 ESC [ 开头，不算用户操作
  sessions.onInput = (x, d) => { if (x.alert && x.alert.subtype !== 'trust' && !/^\x1b[[\]P]/.test(d)) { x.alert = undefined; bridge.send('shell:seen', { sid: x.sid }) } }
  agentList.onAgent = activate
  agentList.onWorkspace = (ws) => show(s, ws)
  sidebar.onSwitch = (ws, root) => {
    fleet.show(s, ws)
    if (root) ops.keys.release() // 切工作台多半是要用它的终端
  }
  sidebar.onTerminal = (ws, dir) => void fleet.openIn(s, ws, dir)
  sidebar.onFile = (path) => void preview.open(s.reach, path)
  sidebar.onSelect = (node) => ops.keys.select(node)
  sidebar.onMenu = (node, root, e) => ops.open(s, node, root, e)
  sidebar.onRemove = async (ws) => {
    const busy = sessions.list.filter((x) => x.ws === ws && x.busy).length
    const detail = `里面还有 ${busy} 个终端在运行程序，会一起结束。文件夹不会删。`
    if (!busy || await ask({ title: `要移除工作台「${base(ws)}」吗？`, detail, yes: '移除' })) s.reach.line.send('shell:remove', { path: ws })
  }
  for (const h of s.heads) {
    h.onToggle = () => fleet.fold(s, !s.folded)
    h.onAdd = () => adder.open(target(s))
    h.onRetry = () => (s.machine.stale ? void upgrade(s) : reconnect(s))
    h.onPower = () => (paused(s) ? reconnect(s) : pause(s))
    h.onMenu = (e) => ops.openHead(headMenu(s), e, h.el)
  }
}

const paused = (s: Station) => s.machine.state === 'paused'
const reconnect = (s: Station) => bridge.send('shell:reconnect', { at: s.id })
/** 服务器上跑着的是旧版：说清楚会结束什么，点了才换 */
async function upgrade(s: Station) {
  const { label, text } = s.machine
  if (await ask({ title: `要升级 ${label} 上的 deck 吗？`, detail: text, yes: '升级', danger: true })) bridge.send('shell:upgrade', { at: s.id })
}
/** 断开，还列在侧栏里。终端留在那头跑 */
const pause = (s: Station) => bridge.send('shell:pause', { at: s.id })
const headMenu = (s: Station): MenuItem[][] => [
  [s.on ? ['add', '添加工作台', () => adder.open(target(s))] : paused(s) ? ['power', '连接', () => reconnect(s)] : s.machine.stale ? ['retry', '升级', () => void upgrade(s)] : ['retry', '重新连接', () => reconnect(s)]],
  s.id ? [
    ...(places.editable(s.id) ? [['edit', '编辑', () => void places.edit(s.id)] as MenuItem] : [['render', '换外观', () => void places.restyle(s.id)] as MenuItem]),
    ...(s.on || s.machine.state === 'joining' ? [['power', '断开', () => pause(s)] as MenuItem] : []),
    ['close', '移出侧栏', () => places.leave(s.id)],
  ] : [],
]

ops.onWorkspace = addWorkspace
ops.onCreated = (s, path) => void preview.open(s.reach, path, '', true)
ops.onMoved = (machine, from, to) => preview.follow(machine, from, to)
places.onLeave = (id, then) => preview.release(id, then)
preview.onClose = () => fleet.focus()
preview.onUnsaved = (path, at) => bridge.send('shell:unsaved', { path, at }) // 退出前外壳要问
preview.onWidth = (w) => bridge.send('shell:preview', { w })
preview.onSource = () => { dressed = ''; refresh() }
tabs.onPick = activate
tabs.onClose = (sid) => { const { sessions } = fleet.current, s = sessions.find(sid); if (s) void sessions.close(s) }
tabs.onAdd = () => void fleet.current.sessions.openHere()

function refresh() {
  const { current, alone, live } = fleet, { sessions, machine } = current
  const booting = !current.id && !current.booted && machine.state === 'joining'
  titleBar.show(booting ? BOOTING : summary(live, machine, alone, doors), live, alone ? undefined : machine.look)
  terms.classList.toggle('dyed', !alone)
  terms.classList.toggle('asking', sessions.active?.alert?.kind === 'approval')
  terms.classList.toggle('quiet', !!sessions.active?.quiet)
  for (const s of fleet.stations) s.render(s === current, alone, showAgents)
  const running = fleet.stations.flatMap((s) => s.sessions.list).filter((s) => s.agent && s.role !== 'secretary')
  secretary.show(fleet.stations[0]!.sessions.list.find((s) => s.role === 'secretary'), watching())
  modes.mark(running)
  if (running.length) lonely.remove()
  else if (!lonely.isConnected) $('agents').append(lonely)
  // 断线条只说正在用的那台，别的看组头。第一次在连的、用户没让连的，空着的屏上会说
  offline.hidden = !bridge.down && (machine.state === 'on' || (machine.state === 'joining' && !current.booted) || (paused(current) && sessions.empty))
  offline.querySelector('span')!.textContent = bridge.down ? '界面和后台的连接断了，正在自动重连。终端还在跑，这时打的字接上后会补发。' : lost(current)
  const again = offline.querySelector('button')!
  again.hidden = bridge.down
  again.textContent = machine.stale ? '升级' : '重新连接'
  places.mark()
  dress()
  if (!sessions.empty || (!current.booted && (current.on || !current.id))) empty.hide()
  else if (machine.state === 'joining') empty.show((!current.booted && machine.text) || `正在连接 ${machine.label}`)
  else if (paused(current)) empty.show(`没有连接 ${machine.label}`, '连接', 'power')
  else if (machine.state === 'off') empty.show(machine.stale ? `${machine.label} 上的 deck 要升级` : `没连上 ${machine.label}`)
  else if (watching()) empty.show(assistant.on ? '正在打开秘书' : assistant.why ? `秘书没开起来：${assistant.why}` : '秘书没开着，再打开会接着聊', assistant.on ? '' : '打开')
  else if (sessions.workspace) empty.show('这个工作台里没有打开的终端', '新终端')
  else empty.show(`${alone ? '' : `${machine.label} 上`}还没有工作台，先添加一个文件夹`, '添加工作台')
}

function lost({ machine: { label, text } }: Station) {
  const why = text || '连接已断开，终端都已结束。'
  return fleet.alone || why.includes(label) ? why : `${label}：${why}`
}

/** 机器的颜色和标记。没变就不碰，免得一直重画 */
let dressed = ''
function dress() {
  const { current, alone, shown } = fleet
  const now = JSON.stringify([current.id, ...shown.map(({ machine: m }) => [m.id, m.label, m.look, m.state])])
  if (now === dressed) return
  dressed = now
  const { look } = current.machine, file = preview.machine === undefined ? undefined : fleet.get(preview.machine)
  setLook(terms, look)
  setLook($('tabs'), look)
  empty.look = look
  setLook(preview.el, file?.machine.look ?? 0)
  preview.mark(file && !alone ? machineTag(file.machine) : undefined)
  adder.mark()
}

/** 侧栏切到「智能体」或「文件夹」 */
function setMode(on: boolean) {
  showAgents = on
  modes.show(on)
  $('agents').hidden = !on
  $('trees').hidden = on
  refresh()
  if (!on) fleet.current.sidebar.reveal()
}
modes.onPick = (on) => { setMode(on); bridge.send('shell:sidebar', { agents: on }) }

$('sidebar').addEventListener('contextmenu', (e) => { if (!(e.target instanceof HTMLInputElement)) e.preventDefault() })
// 按在侧栏空白处、拖窗口的边，都不抢终端的焦点
$('body').addEventListener('mousedown', (e) => { if (!(e.target as Element).closest('#terms, .preview, input')) e.preventDefault() })

// 外壳据此判断提醒要不要弹：正看着的会话不弹。也据此记住当前是哪台、哪个工作台
function view() {
  const { current } = fleet
  bridge.send('shell:view', { at: current.id, sid: current.sessions.active?.sid ?? 0, ws: current.home, focused: document.hasFocus() })
}
addEventListener('focus', () => {
  if (!(document.activeElement instanceof HTMLInputElement) && !preview.focused) fleet.focus()
  preview.sync() // /mnt 下的文件变了没有通知，回来时看一眼
  view()
})
addEventListener('blur', view)

addEventListener('keydown', (e) => {
  const run = (fn: () => void) => { e.preventDefault(); fn() }
  const { sessions } = fleet.current
  if (e.ctrlKey && e.key === 'Tab') run(() => sessions.cycle(e.shiftKey ? -1 : 1))
  else if (tabCommand(e) && e.code === 'KeyT') run(newTerminal)
  else if (tabCommand(e) && e.code === 'KeyW') run(() => sessions.active && void sessions.close(sessions.active))
})

bridge.on('shell', (e) => {
  shell = e
  wanting.push(...e.open ?? [])
  fleet.start(e.current ?? '', e.workspace)
  setMode(e.agents)
  preview.resize(e.previewWidth)
})
bridge.on('open', ({ at = '', path }) => {
  const s = fleet.get(at)
  if (s?.booted) void openPath(s, path)
  else wanting.push({ at, path })
})
bridge.on('activate', ({ sid }) => activate(sid))
bridge.on('secretary', showSecretary)
bridge.on('tell', ({ title, text }) => void tell(title, text))
bridge.onDown = refresh
const entrance = new Entrance($('body'), () => titleBar.sweep(), () => bridge.send('shell:painted'))
bridge.on('enter', () => entrance.play())
offline.querySelector('button')!.onclick = () => { const s = fleet.current; if (s.machine.stale) void upgrade(s); else reconnect(s) }
fleet.current.sessions.render()
