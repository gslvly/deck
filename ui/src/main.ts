import '@xterm/xterm/css/xterm.css'
import { Browser, Clipboard } from '@wailsio/runtime'
import './base.css'
import './style.css'
import './preview.css'
import { AddWorkspace } from './add-workspace'
import { AgentList } from './agent-list'
import { Bridge } from './bridge'
import { ContextMenu, type MenuItem } from './context-menu'
import { base } from './label'
import { NameInput } from './name-input'
import { ModeSwitch } from './mode-switch'
import { runSelfTest } from './selftest'
import { FilePreview } from './file-preview'
import { Sessions } from './sessions'
import { Sidebar } from './sidebar'
import type { Entry, TreeNode } from './tree'
import { remoteFiles } from './remote-files'
import { UndoKey } from './undo-key'
import { DirWatch } from './watch'

const $ = (id: string) => document.getElementById(id)!
const bridge = new Bridge('main')
const sessions = new Sessions(bridge, $('tabs'), $('terms'))
const watch = new DirWatch(bridge)
const sidebar = new Sidebar($('trees'), watch, async (path) => (await bridge.call<{ entries: Entry[] }>('list', { path, hidden: true })).entries)
const adder = new AddWorkspace((prefix) => bridge.call('complete', { prefix }), addWorkspace, () => sessions.active?.view.term.focus())
$('sidebar').append(adder.el)
const agentList = new AgentList($('agents')), modes = new ModeSwitch()
$('sidebar').prepend(modes.el)
const preview = new FilePreview(remoteFiles(bridge), watch, (url) => void Browser.OpenURL(url))
$('body').append(preview.el)
const offline = $('offline'), empty = $('empty')
let workspaces: string[] = [], booted = false, showAgents = false

/** 切到一个工作台并展开 */
function show(ws: string) {
  sessions.show(ws)
  sidebar.expand(ws)
}

async function addWorkspace(path: string) {
  show(await bridge.call<string>('shell:add', { path }))
}

/** 从外面打开的（命令行、再次启动）：打不开时在添加框里说明原因 */
const openPath = (path: string) => addWorkspace(path).catch((e: Error) => adder.open(path, e.message))

const newTerminal = () => (sessions.workspace ? void sessions.openHere() : adder.open())

function activate(sid: number) {
  const s = sessions.find(sid)
  if (s) sessions.activate(s)
}

function refresh() {
  sidebar.mark(sessions.workspace, sessions.list)
  const agents = sessions.list.filter((s) => s.agent)
  modes.mark(agents)
  if (showAgents) agentList.render(workspaces, sessions.workspace, agents, sessions.active?.sid)
  empty.hidden = !booted || !sessions.empty
  empty.querySelector('p')!.textContent = sessions.workspace ? '这个工作台里没有打开的终端' : '还没有工作台，先添加一个文件夹'
  empty.querySelector('button')!.textContent = sessions.workspace ? '新终端' : '添加工作台'
}
empty.querySelector('button')!.onclick = newTerminal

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

sidebar.onSwitch = (ws) => sessions.show(ws)
sidebar.onTerminal = (ws, dir) => void sessions.openIn(ws, dir)
sidebar.onFile = (path) => void preview.open(path)
preview.onClose = () => sessions.active?.view.term.focus()
preview.onUnsaved = (path) => bridge.send('shell:unsaved', { path }) // 退出前外壳要问
preview.onWidth = (w) => bridge.send('shell:preview', { w })
sidebar.onRemove = (ws) => {
  const busy = sessions.list.filter((s) => s.ws === ws && s.busy).length
  if (busy && !confirm(`${base(ws)} 里还有 ${busy} 个终端在运行程序，移除会一起结束。确定移除吗？`)) return
  bridge.send('shell:remove', { path: ws })
}
/** 目录树右键 */
const menu = new ContextMenu()
const undoKey = new UndoKey($('trees'), () => attempt(bridge.call('shell:undo')))
bridge.on('state', ({ undo }) => { undoKey.available = undo })
const attempt = (p: Promise<unknown>) => void p.catch((e: Error) => alert(e.message))
async function paste(dir: TreeNode) {
  await bridge.call('shell:paste', { path: dir.path })
  dir.refresh()
  undoKey.arm()
}
function create(dir: TreeNode, folder: boolean) {
  const naming = new NameInput(folder, async (name, entered) => {
    const path = await bridge.call<string>('shell:create', { path: dir.path, name, folder })
    dir.refresh(path)
    undoKey.arm()
    if (entered && !folder) void preview.open(path, '', true) // 点了别处的，不去抢
  }, () => sessions.active?.view.term.focus())
  dir.insert(naming.el)
  naming.focus()
}
async function remove(path: string) {
  await bridge.call('shell:delete', { path })
  undoKey.arm()
}
sidebar.onMenu = (node, root, e) => {
  const { path } = node
  const items: MenuItem[] = node.dir ? [['新建文件', () => create(node, false)], ['新建文件夹', () => create(node, true)]] : []
  items.push(['复制', () => attempt(bridge.call('shell:copy', { path }))], ['复制路径', () => attempt(Clipboard.SetText(path))])
  if (node.dir) items.push(['粘贴', () => attempt(paste(node))])
  if (node.dir && !root) items.push(['新开为工作台', () => attempt(addWorkspace(path))])
  if (!root) items.push(['删除', () => {
    if (confirm(`确定删除「${base(path)}」${node.dir ? '和里面的所有内容' : ''}吗？\n\n会先移到临时目录放 30 天，在左侧按 Ctrl+Z 可以恢复。`)) attempt(remove(path))
  }])
  menu.open(items, e, node.row)
}
$('sidebar').addEventListener('contextmenu', (e) => { if (!(e.target instanceof HTMLInputElement)) e.preventDefault() })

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
  if (!e.ctrlKey) return
  const run = (fn: () => void) => { e.preventDefault(); fn() }
  if (e.key === 'Tab') run(() => sessions.cycle(e.shiftKey ? -1 : 1))
  else if (e.shiftKey && e.code === 'KeyT') run(newTerminal)
  else if (e.shiftKey && e.code === 'KeyW') run(() => sessions.active && sessions.close(sessions.active))
})

let shell = { selftest: '', started: 0, workspace: '', agents: false, previewWidth: 0, open: undefined as string[] | null | undefined }
bridge.on('shell', (e) => { shell = { ...shell, ...e }; setMode(shell.agents); preview.resize(shell.previewWidth) })
bridge.on('workspaces', ({ list }) => {
  const at = workspaces.indexOf(sessions.workspace)
  workspaces = list
  sidebar.set(list)
  sessions.keep(list)
  // 当前的被移除了，换到它旁边那个
  if (at >= 0 && !list.includes(sessions.workspace)) show(list[Math.min(at, list.length - 1)] ?? '')
  refresh()
})
bridge.on('state', refresh)
bridge.on('open', ({ path }) => void openPath(path))
bridge.on('new', newTerminal)
bridge.on('activate', ({ sid }) => activate(sid))
bridge.on('bridge-exit', () => { offline.hidden = false; refresh() })
offline.querySelector('button')!.onclick = () => bridge.send('shell:reconnect')

bridge.on('ready', async () => {
  offline.hidden = true
  if (booted) {
    watch.renewAll()
    return sessions.reopen()
  }
  booted = true
  for (const dir of shell.open ?? []) await openPath(dir)
  const last = workspaces.includes(shell.workspace) ? shell.workspace : workspaces[0]
  if (!sessions.workspace && last) show(last)
  refresh()
  if (shell.selftest) return runSelfTest(shell.selftest, bridge, sessions, shell.started, addWorkspace)
})
sessions.render()
