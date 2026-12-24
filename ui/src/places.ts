// 侧栏最下面的「连接服务器」：点开列出这台电脑和各台服务器，点没连的就连进这个窗口，点已连的就切过去
import type { Bridge, Place, PlaceList } from './bridge'
import { ask, tell } from './dialog'
import type { Fleet } from './fleet'
import { icon, iconButton } from './icons'
import { el } from './label'
import { Emblem } from './machine/emblem'
import { setLook } from './machine/look'
import { pickLook } from './machine/look-dialog'
import { ServerDialog } from './server-dialog'

interface Row { id: string; look: number; el: HTMLElement; go: HTMLElement; tag: HTMLElement; emblem: Emblem }
const STATES = { on: '已连接', joining: '连接中', off: '没连上', paused: '未连接' }

export class Places {
  /** 要从窗口里去掉一台了，外层先把开着的文件收好再 then */
  onLeave = (_id: string, then: () => void) => then()
  private bar = el('button', 'connect')
  private panel = el('div', 'places')
  private list: PlaceList = { here: { name: '', kind: '' }, servers: [], hosts: [] }
  private rows: Row[] = []
  private dialog?: ServerDialog
  private opened?: AbortController

  constructor(private host: HTMLElement, private bridge: Bridge, private fleet: Fleet) {
    this.bar.append(icon('server'), el('span', 'name', '连接服务器'), icon('swap'))
    this.bar.title = '列出这台电脑和各台服务器'
    this.bar.ariaExpanded = 'false'
    this.bar.onmousedown = (e) => e.preventDefault() // 不抢终端的焦点
    this.bar.onclick = () => (this.opened ? this.close() : void this.open())
    host.append(this.bar)
    bridge.on('places', () => void this.open())
    bridge.on('place-step', ({ step }) => this.dialog?.step(step))
    bridge.on('shell', () => void this.refresh()) // 这时才和外壳说得上话
  }

  /** 是不是在 Deck 里添加的，能编辑 */
  editable(id: string) { return this.list.servers.some((s) => s.id === id) }

  async edit(id: string) {
    await this.refresh()
    const place = this.list.servers.find((s) => s.id === id)
    if (place) this.add(place)
  }

  /** 别的服务器用着的外观 */
  private taken(id?: string) { return [...this.list.servers, ...this.list.hosts.filter((h) => h.joined)].filter((s) => s.id !== id).map((s) => s.look) }

  /** 不能编辑的（~/.ssh/config 里的）只换外观 */
  async restyle(id: string) {
    await this.refresh()
    const now = this.fleet.get(id)?.machine
    const look = now && await pickLook(now.label, now.look, this.taken(id))
    if (look) await this.bridge.call('place:look', { place: id, look }).catch((e: Error) => tell('没有换', e.message))
  }

  add(place?: Place) {
    this.close()
    const taken = this.taken(place?.id)
    this.dialog = new ServerDialog(this.bridge, place, taken, async (joined) => {
      await this.refresh()
      if (!joined || place?.joined) return
      const made = this.list.servers.find((s) => s.host === joined.host.trim() && s.port === joined.port && s.user === joined.user.trim())
      if (made) this.fleet.meet(made.id)
    })
  }

  /** 从侧栏里去掉。终端留在那头跑 */
  leave(id: string) { this.onLeave(id, () => this.ask('没有移出', 'place:close', id)) }

  /** 机器的情况变了，列表开着就跟着变 */
  mark() {
    for (const { id, look, el, go, tag, emblem } of this.rows) {
      const s = this.fleet.get(id), state = s?.known ? s.machine.state : undefined, now = s?.known ? s.machine.look : look
      tag.textContent = state ? STATES[state] : ''
      tag.hidden = !state
      tag.classList.toggle('on', state === 'on')
      go.ariaCurrent = s === this.fleet.current ? 'true' : null
      setLook(el, now)
      emblem.show({ look: now, state: state ?? 'off', busy: false })
    }
  }

  private async refresh() { this.list = await this.bridge.call<PlaceList>('place:list').catch(() => this.list) }

  private ask(failed: string, m: string, place: string) {
    return this.bridge.call(m, { place }).catch((e: Error) => tell(failed, e.message)).then(() => this.refresh())
  }

  private async open() {
    await this.refresh() // 可能在别处加过
    if (this.opened) return
    const { here, servers, hosts } = this.list
    const plus = el('button', 'add-server')
    plus.append(icon('add'), el('span', '', '添加服务器'))
    plus.onclick = () => this.add()
    this.rows = [
      this.row('', here.name, `本机 · ${here.kind}`, 0),
      ...servers.map((s) => this.row(s.id, s.label, address(s), s.look, s)),
      ...hosts.map((h) => this.row(h.id, h.id, '来自 ~/.ssh/config', h.look)),
    ]
    this.panel.replaceChildren(...this.rows.map((r) => r.el), plus)
    this.host.append(this.panel)
    this.mark()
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
    this.rows.splice(0).forEach((r) => r.emblem.dispose())
    this.panel.remove()
  }

  private row(id: string, name: string, note: string, look: number, saved?: Place): Row {
    const row = el('div', 'place'), go = el('button', 'go'), text = el('span', 'text'), tag = el('span', 'tag'), emblem = new Emblem(28)
    text.append(el('span', 'name', name), el('span', 'note', note))
    go.append(emblem.el, text, tag)
    go.onpointerenter = () => emblem.touch(true)
    go.onpointerleave = () => emblem.touch(false)
    go.onclick = () => { this.close(); this.pick(id, name) }
    row.append(go)
    if (saved) {
      const edit = iconButton('edit', `编辑 ${name}`, { className: 'act' }), remove = iconButton('trash', `移除 ${name}`, { className: 'act' })
      edit.onclick = () => this.add(saved)
      remove.onclick = () => void this.remove(saved)
      row.append(edit, remove)
    }
    return { id, look, el: row, go, tag, emblem }
  }

  private pick(id: string, name: string) {
    this.fleet.meet(id) // 不在窗口里的，连进来时再切过去
    const s = this.fleet.get(id)
    if (!s?.known || s.machine.state === 'paused') void this.ask(`连不上 ${name}`, 'place:open', id)
  }

  private async remove(p: Place) {
    this.close()
    const joined = !!this.fleet.get(p.id)?.known
    const detail = `${joined ? '会先断开。' : ''}存着的密码会一起删掉。服务器上的文件和还在跑的终端都不动。`
    if (!await ask({ title: `要移除服务器「${p.label}」吗？`, detail, yes: '移除', danger: true })) return
    this.onLeave(p.id, () => this.ask('没有移除', 'place:remove', p.id))
  }
}

const address = (s: Place) => `${s.user}@${s.host}${s.port === 22 ? '' : `:${s.port}`}`
