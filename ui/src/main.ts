import '@xterm/xterm/css/xterm.css'
import { Browser, Clipboard } from '@wailsio/runtime'
import './base.css'
import './top.css'
import './style.css'
import './sidebar.css'
import './preview.css'
import './places.css'
import { AddWorkspace } from './add-workspace'
import { AgentList } from './agent-list'
import { Bridge } from './bridge'
import { ContextMenu, type MenuItem } from './context-menu'
import { ask, tell } from './dialog'
import { Entrance } from './entrance'
import { EmptyScreen } from './empty'
import { base, el } from './label'
import { FileDrop } from './file-drop'
import { NameInput } from './name-input'
import { ModeSwitch } from './mode-switch'
import { runSelfTest } from './selftest'
import { FilePreview } from './file-preview'
import { FILE_MANAGER, keyName, MAC, tabCommand } from './platform'
import { PathDrag } from './path-drag'
import { Places } from './places'
import { Sessions } from './sessions'
import { quote, relative } from './shell-path'
import { Sidebar } from './sidebar'
import type { Entry, TreeNode } from './tree'
import { remoteFiles } from './remote-files'
import { BOOTING, summary } from './summary'
import { TabStrip } from './tab-strip'
import { TitleBar } from './title-bar'
import { TreeKeys } from './tree-keys'
import { TreeLight } from './tree-light'
import { DirWatch } from './watch'

const $ = (id: string) => document.getElementById(id)!
document.documentElement.classList.toggle('mac', MAC)
const bridge = new Bridge('main')
const tabs = new TabStrip($('tabs')), titleBar = new TitleBar($('top'), $('sign'), tabs, $('terms'))
const sessions = new Sessions(bridge, tabs, $('terms'))
sessions.onOutput = (sid, size) => titleBar.feed(sid, size)
const watch = new DirWatch(bridge)
const sidebar = new Sidebar($('trees'), watch, async (path) => (await bridge.call<{ entries: Entry[] }>('list', { path, hidden: true })).entries)
const adder = new AddWorkspace((prefix) => bridge.call('complete', { prefix }), addWorkspace, () => sessions.active?.view.term.focus())
const agentList = new AgentList($('agents')), modes = new ModeSwitch(), head = el('div', 'head')
head.append(modes.el, adder.el)
$('sidebar').prepend(head)
new TreeLight($('trees'))
new Places($('place'), bridge)
const preview = new FilePreview(remoteFiles(bridge), watch, (url) => void Browser.OpenURL(url))
$('body').append(preview.el)
const offline = $('offline'), empty = new EmptyScreen($('empty'), () => newTerminal())
let workspaces: string[] = [], booted = false, connected = false, showAgents = false

/** 切到一个工作台并展开 */
function show(ws: string) {
  treeKeys.release()
  sessions.show(ws)
  sidebar.expand(ws)
}

async function addWorkspace(path: string) {
  show(await bridge.call<string>('shell:add', { path }))
}

/** 从外面打开的（命令行、再次启动）：打不开时在添加框里说明原因 */
const openPath = (path: string) => addWorkspace(path).catch((e: Error) => adder.open(path, e.message))

const newTerminal = () => {
  treeKeys.release()
  if (sessions.workspace) void sessions.openHere()
  else adder.open()
}

function activate(sid: number) {
  const s = sessions.find(sid)
  if (!s) return
  treeKeys.release()
  sessions.activate(s)
}

function refresh() {
  titleBar.show(connected || booted || !offline.hidden ? summary(sessions.list, connected, shell.host) : BOOTING, sessions.list)
  $('terms').classList.toggle('asking', sessions.active?.alert?.kind === 'approval')
  $('terms').classList.toggle('quiet', !!sessions.active?.quiet)
  sidebar.mark(sessions.workspace, sessions.list)
  const agents = sessions.list.filter((s) => s.agent)
  modes.mark(agents)
  if (showAgents) agentList.render(workspaces, sessions.workspace, agents, sessions.active?.sid)
  if (!booted || !sessions.empty) empty.hide()
  else if (sessions.workspace) empty.show('这个工作台里没有打开的终端', '新终端')
  else empty.show('还没有工作台，先添加一个文件夹', '添加工作台')
}

/** 侧栏切到「智能体」或「文件夹」 */
function setMode(agents: boolean) {
  showAgents = agents
  modes.show(agents)
  $('agents').hidden = !agents
  $('trees').hidden = agents
  if (!agents) sidebar.reveal()
  refresh()
}
modes.onPick = (agents) => { setMode(agents); bridge.send('shell:sidebar', { agents }) }
agentList.onAgent = activate
agentList.onWorkspace = show

sidebar.onSwitch = (ws, root) => {
  sessions.show(ws)
  if (root) treeKeys.release() // 切工作台多半是要用它的终端
}
sidebar.onTerminal = (ws, dir) => void sessions.openIn(ws, dir)
sidebar.onFile = (path) => void preview.open(path)
preview.onClose = () => sessions.active?.view.term.focus()
preview.onUnsaved = (path) => bridge.send('shell:unsaved', { path }) // 退出前外壳要问
preview.onWidth = (w) => bridge.send('shell:preview', { w })
sidebar.onRemove = async (ws) => {
  const busy = sessions.list.filter((s) => s.ws === ws && s.busy).length
  const detail = `里面还有 ${busy} 个终端在运行程序，会一起结束。文件夹不会删。`
  if (!busy || await ask({ title: `要移除工作台「${base(ws)}」吗？`, detail, yes: '移除' })) bridge.send('shell:remove', { path: ws })
}
/** 目录树右键 */
const menu = new ContextMenu()
const treeKeys = new TreeKeys($('trees'), {
  copy: (node) => attempt(copy(node.path)),
  paste: (node) => attempt(paste(node.dir ? node : node.parent!)), // 选中文件就粘贴到它旁边
  undo: () => attempt(bridge.call('shell:undo')),
})
sidebar.onSelect = (node) => treeKeys.select(node)
bridge.on('state', ({ undo }) => { treeKeys.available = undo })
const attempt = (p: Promise<unknown>) => void p.catch((e: Error) => tell('没有做成', e.message))
let copying: Promise<unknown> = Promise.resolve()
const copy = (path: string) => (copying = bridge.call('shell:copy', { path }))
async function paste(dir: TreeNode) {
  await copying.catch(() => {}) // 刚按完复制就粘贴，等它放进剪贴板
  const { parent } = dir
  const to = await bridge.call<string>('shell:paste', { path: dir.path, beside: parent?.path ?? '' })
  ;(parent && to === parent.path ? parent : dir).refresh()
  treeKeys.arm()
}
/** 从资源管理器拖进来的，复制到指着的文件夹里 */
const fileDrop = new FileDrop($('trees'), () => sidebar.root)
bridge.on('dropped', ({ files }) => { const dir = fileDrop.take(); if (dir) attempt(receive(dir, files)) })
async function receive(dir: TreeNode, files: string[]) {
  const [first] = await bridge.call<string[]>('shell:drop', { path: dir.path, files })
  dir.refresh(first)
  treeKeys.arm()
}
/** 目录树里的一行拖进终端，填上相对路径，接着就能打字 */
new PathDrag($('trees'), $('terms'), {
  label: (node) => (sessions.active ? quote(relative(sessions.active.cwd, node.path)) : ''),
  drop: (node) => attempt(insertPath(node.path)),
})
async function insertPath(path: string) {
  const s = sessions.active
  if (!s) return
  treeKeys.release()
  s.view.term.focus()
  const [now] = await bridge.call<{ cwd?: string }[]>('info', { sids: [s.sid] }) // 记着的目录可能晚一两秒，现问一次
  if (sessions.list.includes(s)) s.view.term.paste(`${quote(relative(now?.cwd ?? s.cwd, path))} `)
}
function create(dir: TreeNode, folder: boolean) {
  const naming = new NameInput(folder, async (name, entered) => {
    const path = await bridge.call<string>('shell:create', { path: dir.path, name, folder })
    dir.refresh(path)
    treeKeys.arm()
    if (entered && !folder) void preview.open(path, '', true) // 点了别处的，不去抢
  }, () => sessions.active?.view.term.focus())
  dir.insert(naming.el)
  naming.focus()
}
async function remove({ path, dir }: TreeNode) {
  const detail = '会先移到临时目录放 30 天，在左侧按 ' + keyName('Z') + ' 可以恢复。'
  if (!await ask({ title: `要删除「${base(path)}」${dir ? '和里面的所有内容' : ''}吗？`, detail, yes: '删除', danger: true })) return
  await bridge.call('shell:delete', { path })
  treeKeys.arm()
}
sidebar.onMenu = (node, root, e) => {
  const { path, dir } = node
  menu.open([
    dir ? [['newFile', '新建文件', () => create(node, false)], ['newFolder', '新建文件夹', () => create(node, true)]] : [],
    [['copy', '复制', () => attempt(copy(path))], ['path', '复制路径', () => attempt(Clipboard.SetText(path))], ...(dir ? [['paste', '粘贴', () => attempt(paste(node))] as MenuItem] : [])],
    [
      ...(dir && !root ? [['workspace', '新开为工作台', () => attempt(addWorkspace(path))] as MenuItem] : []),
      ...(shell.host ? [] : [['reveal', `在${FILE_MANAGER}中打开`, () => attempt(bridge.call('shell:reveal', { path, folder: dir }))] as MenuItem]), // 别的机器上的，这台电脑打不开
    ],
    root ? [] : [['trash', '删除', () => attempt(remove(node)), true]],
  ], e, node.row)
}
$('sidebar').addEventListener('contextmenu', (e) => { if (!(e.target instanceof HTMLInputElement)) e.preventDefault() })
// 按在侧栏空白处、拖窗口的边，都不抢终端的焦点
$('body').addEventListener('mousedown', (e) => { if (!(e.target as Element).closest('#terms, .preview, input')) e.preventDefault() })

// 外壳据此判断提醒要不要弹：正看着的会话不弹。也据此记住当前工作台
const view = () => bridge.send('shell:view', { sid: sessions.active?.sid ?? 0, ws: sessions.workspace, focused: document.hasFocus() })
sessions.onActivate = () => { view(); refresh() }
addEventListener('focus', () => {
  if (!(document.activeElement instanceof HTMLInputElement) && !preview.focused) sessions.active?.view.term.focus()
  preview.sync() // /mnt 下的文件变了没有通知，回来时看一眼
  view()
})
addEventListener('blur', view)
// 终端自己发的应答（焦点、光标位置）以 ESC [ 开头，不算用户操作
sessions.onInput = (s, d) => { if (s.alert && !/^\x1b[[\]P]/.test(d)) { s.alert = undefined; bridge.send('shell:seen', { sid: s.sid }) } }

addEventListener('keydown', (e) => {
  const run = (fn: () => void) => { e.preventDefault(); fn() }
  if (e.ctrlKey && e.key === 'Tab') run(() => sessions.cycle(e.shiftKey ? -1 : 1))
  else if (tabCommand(e) && e.code === 'KeyT') run(newTerminal)
  else if (tabCommand(e) && e.code === 'KeyW') run(() => sessions.active && void sessions.close(sessions.active))
})

let shell = { selftest: '', started: 0, workspace: '', agents: false, previewWidth: 0, open: undefined as string[] | null | undefined, host: '' }
bridge.on('shell', (e) => { shell = { ...shell, ...e }; document.title = shell.host ? `Deck — ${shell.host}` : 'Deck'; setMode(shell.agents); preview.resize(shell.previewWidth) })
bridge.on('workspaces', ({ list }) => {
  const at = workspaces.indexOf(sessions.workspace)
  workspaces = list
  sidebar.set(list)
  sessions.keep(list)
  // 当前的被移除了，换到它旁边那个
  if (at >= 0 && !list.includes(sessions.workspace)) show(list[Math.min(at, list.length - 1)] ?? '')
  refresh()
})
bridge.on('state', (s) => { connected = s.connected; refresh() })
bridge.on('open', ({ path }) => void openPath(path))
bridge.on('new', newTerminal)
const entrance = new Entrance($('body'), () => titleBar.sweep(), () => bridge.send('shell:painted'))
bridge.on('enter', () => entrance.play())
bridge.on('activate', ({ sid }) => activate(sid))
bridge.on('tell', ({ title, text }) => void tell(title, text))
/** 第几次连上。又断了、又连上了，前一次没做完的就不做了 */
let turn = 0
const lost = offline.querySelector('span')!, ENDED = lost.textContent
bridge.on('bridge-exit', ({ text }) => {
  turn++
  connected = false
  lost.textContent = text || ENDED
  offline.hidden = false
  refresh()
})
offline.querySelector('button')!.onclick = () => bridge.send('shell:reconnect')

bridge.on('ready', async ({ keep, fresh, sessions: kept }) => {
  const mine = ++turn
  offline.hidden = true
  if (booted) watch.renewAll()
  if (booted && (!keep || fresh)) return sessions.reopen()
  if (keep) await sessions.adopt(kept ?? []) // 先接回来再切工作台，不然会以为里面没有终端，多开一个
  if (booted || mine !== turn) return
  booted = true
  for (const dir of shell.open ?? []) await openPath(dir)
  const last = workspaces.includes(shell.workspace) ? shell.workspace : workspaces[0]
  if (!sessions.workspace && last) show(last)
  refresh()
  if (shell.selftest) return runSelfTest(shell.selftest, bridge, sessions, shell.started, addWorkspace)
})
sessions.render()
