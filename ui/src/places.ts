// 侧栏最下面那一条：现在在哪台电脑上。点开列出这台电脑和各台服务器，点哪个就打开哪个的窗口
import type { Bridge, Place, PlaceList } from './bridge'
import { ask, tell } from './dialog'
import { icon, iconButton } from './icons'
import { el } from './label'
import { ServerDialog } from './server-dialog'

export class Places {
  private bar = el('button', 'where')
  private name = el('span', 'name')
  private tag = el('span', 'tag')
  private panel = el('div', 'places')
  private list: PlaceList = { self: '', here: { name: '', kind: '' }, servers: [], hosts: [] }
  private dialog?: ServerDialog
  private opened?: AbortController
  private connected = false

  constructor(private host: HTMLElement, private bridge: Bridge) {
    this.bar.ariaExpanded = 'false'
    this.bar.onmousedown = (e) => e.preventDefault() // 不抢终端的焦点
    this.bar.onclick = () => (this.opened ? this.close() : void this.open())
    host.append(this.bar)
    bridge.on('places', () => void this.open())
    bridge.on('place-step', ({ step }) => this.dialog?.step(step))
    bridge.on('state', ({ connected }) => { this.connected = connected; this.mark() })
    bridge.on('shell', () => void this.refresh()) // 这时才和外壳说得上话
  }

  add(place?: Place) {
    this.close()
    this.dialog = new ServerDialog(this.bridge, place, () => void this.refresh())
  }

  private async refresh() {
    this.list = await this.bridge.call<PlaceList>('place:list').catch(() => this.list)
    const { self, here, servers } = this.list
    const far = servers.find((s) => s.id === self)
    this.name.textContent = self ? far?.label ?? self : here.name
    this.tag.textContent = self ? 'SSH' : here.kind
    this.tag.classList.toggle('ssh', !!self)
    this.bar.title = self ? `经 SSH 连着 ${far ? address(far) : self}` : `在这台电脑上（${here.kind}）`
    this.bar.replaceChildren(icon(self ? 'server' : 'computer'), this.name, this.tag, icon('swap'))
    this.mark()
  }

  private mark() { this.bar.classList.toggle('off', !!this.list.self && !this.connected) }

  private async open() {
    await this.refresh() // 别的窗口可能刚加过
    if (this.opened) return
    const { self, here, servers, hosts } = this.list
    const plus = el('button', 'add-server')
    plus.append(icon('add'), el('span', '', '添加服务器'))
    plus.onclick = () => this.add()
    this.panel.replaceChildren(
      this.row('computer', here.name, '', here.kind, !self, ''),
      ...servers.map((s) => this.row('server', s.label, address(s), 'SSH', self === s.id, s.id, s)),
      ...hosts.map((h) => this.row('server', h, '来自 ~/.ssh/config', 'SSH', self === h, h)),
      plus)
    this.host.append(this.panel)
    this.bar.ariaExpanded = 'true'
    this.opened = new AbortController()
    const { signal } = this.opened, capture = true
    addEventListener('mousedown', (e) => { if (!this.host.contains(e.target as Node)) this.close() }, { signal, capture })
    addEventListener('blur', () => this.close(), { signal })
    addEventListener('keydown', (e) => {
      if (e.key !== 'Escape') return
      this.close()
      e.preventDefault()
      e.stopImmediatePropagation() // 只收列表，不能传给终端里的程序
    }, { signal, capture })
  }

  private close() {
    this.opened?.abort()
    this.opened = undefined
    this.bar.ariaExpanded = 'false'
    this.panel.remove()
  }

  private row(picture: 'computer' | 'server', name: string, note: string, tag: string, current: boolean, id: string, saved?: Place) {
    const row = el('div', 'place'), go = el('button', 'go'), text = el('span', 'text'), mark = el('span', `tag ${tag === 'SSH' ? 'ssh' : ''}`, tag)
    text.append(el('span', 'name', name), ...(note ? [el('span', 'note', note)] : []))
    go.append(icon(picture), text, mark)
    go.onclick = () => { this.close(); if (!current) this.bridge.call('place:open', { place: id }).catch((e: Error) => tell(`打不开 ${name}`, e.message)) }
    if (current) go.ariaCurrent = 'true'
    row.append(go)
    if (!saved) return row
    const edit = iconButton('edit', `编辑 ${name}`, { className: 'act' })
    edit.onclick = () => this.add(saved)
    row.append(edit)
    if (current) return row // 正连着的不能移除
    const remove = iconButton('trash', `移除 ${name}`, { className: 'act' })
    remove.onclick = () => void this.remove(saved)
    row.append(remove)
    return row
  }

  private async remove(p: Place) {
    this.close()
    const detail = '存着的密码会一起删掉。服务器上的文件和还在跑的终端都不动。'
    if (!await ask({ title: `要移除服务器「${p.label}」吗？`, detail, yes: '移除', danger: true })) return
    await this.bridge.call('place:remove', { place: p.id }).catch((e: Error) => tell('没有移除', e.message))
  }
}

const address = (s: Place) => `${s.user}@${s.host}${s.port === 22 ? '' : `:${s.port}`}`
