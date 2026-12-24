// 添加、编辑服务器的窗口：填地址和登录方式，连一次试试，连上了才算数。连的过程由外壳做，这里照着它说的显示
import { parseAddress } from './address'
import type { Bridge, KeyFile, Place, ServerInfo, Tried } from './bridge'
import { icon } from './icons'
import { el } from './label'
import { LookPicker } from './machine/look-picker'
import { CHOICES, setLook } from './machine/look'
import { Tether, type Stage } from './tether'

const STEPS: Partial<Record<Stage, string>> = {
  dial: '正在找这台服务器', login: '找到了，正在登录', check: '登录上了，看看有没有 deck',
  install: '第一次连，正在装 deck', open: '好了',
}
type Field = HTMLInputElement

export class ServerDialog {
  private dialog = el('dialog', 'server')
  private form = el('form')
  private tether = new Tether()
  private title = el('h2')
  private lead = el('p')
  private fields = el('div', 'fields')
  private print = el('code', 'print')
  private error = el('div', 'error')
  private footer = el('footer')
  private host = field('IP 或域名')
  private port = field('22')
  private user = field('')
  private name = field('选填')
  private password = field('')
  private phrase = field('')
  private phraseRow = labelled('密钥的口令', this.phrase)
  private byKey = el('button', '', '密钥')
  private byPassword = el('button', '', '密码')
  private keyList = el('div', 'keys')
  private keyRow = el('div', 'way')
  private passwordRow = el('div', 'way')
  private keys: KeyFile[] = []
  private picked = ''
  private useKey = true
  /** 用户自己选过登录方式了，不再替他换 */
  private chosen = false
  private turn = 0
  /** 刚确认过指纹的地址。密码填错了再连，不用又确认一次 */
  private trusted = { address: '', key: '' }
  private looks: LookPicker
  /** 连上了的那台 */
  private joined?: ServerInfo

  /** 开着时只有一个；place 是要改的那台；taken 是别的服务器用着的外观。收起时说连上了哪台，没有就是取消了，或者只换了外观 */
  constructor(private bridge: Bridge, private place: Place | undefined, taken: number[], private onClose: (joined?: ServerInfo) => void) {
    this.looks = new LookPicker(place?.look || (CHOICES.find((c) => !taken.includes(c)) ?? CHOICES[0]!), taken)
    setLook(this.dialog, this.looks.value) // 那束光、按钮都跟着选中的外观变颜色
    this.looks.onPick = (look) => { setLook(this.dialog, look); this.offer() }
    this.password.type = this.phrase.type = 'password'
    this.port.inputMode = 'numeric'
    this.error.role = 'alert'
    this.lead.role = 'status'
    this.build()
    if (place) this.fill(place)
    else this.user.value = 'root'
    this.way(this.useKey)
    this.edit()
    document.body.append(this.dialog)
    this.dialog.showModal()
    ;(place ? this.name : this.host).focus()
    void this.findKeys()
  }

  /** 外壳说连到哪一步了 */
  step(stage: Stage) {
    if (!this.dialog.classList.contains('busy')) return
    this.tether.show(stage)
    this.lead.textContent = STEPS[stage] ?? ''
  }

  private build() {
    const { form, dialog } = this
    const ways = el('div', 'ways')
    for (const b of [this.byKey, this.byPassword]) b.type = 'button'
    this.byKey.onclick = () => { this.chosen = true; this.way(true) }
    this.byPassword.onclick = () => { this.chosen = true; this.way(false); this.password.focus() }
    ways.append(this.byKey, this.byPassword)
    this.phraseRow.hidden = true
    this.keyRow.append(this.keyList, this.phraseRow)
    this.passwordRow.append(this.password)
    this.password.ariaLabel = '密码'
    const where = el('div', 'pair where-to'), who = el('div', 'pair'), login = el('div', 'login')
    where.append(labelled('地址', this.host), labelled('端口', this.port))
    who.append(labelled('用户名', this.user), labelled('名字', this.name))
    login.append(el('span', 'caption-text', '登录方式'), ways, this.keyRow, this.passwordRow)
    const outside = el('div', 'outside')
    outside.append(el('span', 'caption-text', '外观'), this.looks.el)
    this.fields.append(where, who, outside, login)
    form.append(this.tether.el, this.title, this.lead, this.fields, this.print, this.error, this.footer)
    dialog.append(form)
    form.onsubmit = (e) => { e.preventDefault(); if (!this.fields.hidden) void (this.restyled ? this.restyle(this.place!.id) : this.connect()) }
    form.oninput = () => { this.error.textContent = ''; this.offer() }
    this.host.onchange = () => this.spread()
    this.host.onpaste = () => setTimeout(() => this.spread())
    dialog.onmousedown = (e) => { if (e.target === dialog && !this.typed) dialog.close() }
    dialog.onclose = () => { this.turn++; this.bridge.send('place:cancel'); dialog.remove(); this.onClose(this.joined) }
  }

  /** 填过东西了，点到窗外不能白填 */
  private get typed() { return this.host.value !== (this.place?.host ?? '') || !!this.password.value || !!this.phrase.value }

  private fill(p: Place) {
    this.host.value = p.host
    this.port.value = p.port === 22 ? '' : String(p.port)
    this.user.value = p.user
    this.name.value = p.name ?? ''
    this.picked = p.key ?? ''
    this.useKey = !!p.key
    this.chosen = true
    this.password.placeholder = p.key ? '' : '不改就空着'
  }

  private spread() {
    const { host, user, port } = parseAddress(this.host.value)
    this.host.value = host
    if (user) this.user.value = user
    if (port) this.port.value = String(port)
  }

  private way(key: boolean) {
    this.resize(() => {
      this.useKey = key
      this.byKey.ariaPressed = String(key)
      this.byPassword.ariaPressed = String(!key)
      this.keyRow.hidden = !key
      this.passwordRow.hidden = key
    })
    this.offer()
  }

  private async findKeys() {
    this.keys = await this.bridge.call<KeyFile[]>('place:keys').catch(() => [])
    if (!this.dialog.isConnected) return
    if (!this.picked) this.picked = this.keys.find((k) => /ed25519/.test(k.name))?.path ?? this.keys[0]?.path ?? ''
    this.showKeys()
    if (!this.keys.length && !this.chosen) this.way(false) // 一把都没有，多半是用密码
  }

  private showKeys() {
    const list = [...this.keys]
    if (this.picked && !list.some((k) => k.path === this.picked)) list.push({ path: this.picked, name: this.picked.split(/[\\/]/).pop()!, from: '' })
    const pick = el('button', 'other', '选别的文件…')
    pick.type = 'button'
    pick.onclick = async () => {
      const path = await this.bridge.call<string>('place:pick').catch((e: Error) => { this.error.textContent = e.message; return '' })
      if (path) this.pick(path)
    }
    this.resize(() => this.keyList.replaceChildren(...list.map((k) => {
      const b = el('button', 'key-file')
      b.type = 'button'
      b.title = k.path
      b.ariaPressed = String(k.path === this.picked)
      b.append(icon('key'), el('span', 'name', k.name), el('span', 'from', k.from))
      b.onclick = () => this.pick(k.path)
      return b
    }), pick))
    this.offer()
  }

  private pick(path: string) {
    this.picked = path
    this.phraseRow.hidden = true
    this.phrase.value = this.error.textContent = ''
    this.showKeys()
  }

  /** 回到填写的样子 */
  private edit(error = '') {
    this.resize(() => {
      this.dialog.classList.remove('busy')
      this.tether.show(error ? 'fail' : 'idle')
      this.title.textContent = this.place ? '编辑服务器' : '添加服务器'
      this.lead.textContent = this.place ? '除了外观，改别的会重新连一次。' : '那边没有 deck 的话，会自动装上。'
      this.fields.hidden = false
      this.print.hidden = true
      this.error.textContent = error
      this.offer()
    })
  }

  /** 只换了外观，不用重新连 */
  private get restyled() {
    const { place: p } = this
    return !!p && this.looks.value !== p.look && !this.typed && this.port.value.trim() === (p.port === 22 ? '' : String(p.port))
      && this.user.value === p.user && this.name.value === (p.name ?? '') && this.useKey === !!p.key && (!this.useKey || this.picked === p.key)
  }

  private offer() { if (!this.fields.hidden) this.buttons(['取消', () => this.dialog.close()], [this.restyled ? '保存' : '连接']) }

  private async restyle(id: string) {
    try {
      await this.bridge.call('place:look', { place: id, look: this.looks.value })
      this.dialog.close()
    } catch (e) {
      this.error.textContent = (e as Error).message
    }
  }

  private async connect() {
    this.spread()
    const mine = ++this.turn, key = this.useKey
    if (key && !this.picked) { this.error.textContent = '还没选密钥'; return }
    const port = this.port.value.trim()
    const server: ServerInfo = { name: this.name.value, host: this.host.value, port: port ? Number(port) || -1 : 22, user: this.user.value, key: key ? this.picked : '', look: this.looks.value }
    const address = `${server.host}:${server.port}`, trust = this.trusted.address === address ? this.trusted.key : ''
    this.resize(() => {
      this.dialog.classList.add('busy')
      this.title.textContent = `正在连接 ${server.name || server.host}`
      this.fields.hidden = this.print.hidden = true
      this.error.textContent = ''
      this.buttons(['取消', () => { this.turn++; this.bridge.send('place:cancel'); this.edit() }])
    })
    this.step('dial')
    try {
      const got = await this.bridge.call<Tried>('place:connect', { place: this.place?.id ?? '', server, secret: key ? this.phrase.value : this.password.value, trust })
      if (mine !== this.turn) return
      if (got.trust) this.confirm(got.trust, address)
      else if (got.passphrase) this.askPhrase()
      else { this.joined = server; this.step('open'); setTimeout(() => this.dialog.close(), 650) } // 让光走到头
    } catch (e) {
      if (mine === this.turn) this.edit((e as Error).message)
    }
  }

  private askPhrase() {
    this.edit()
    this.tether.show('ask')
    this.lead.textContent = '这把密钥有口令，填上再连。'
    this.resize(() => { this.phraseRow.hidden = false })
    this.phrase.focus()
  }

  private confirm({ key, print, changed }: NonNullable<Tried['trust']>, address: string) {
    this.resize(() => {
      this.dialog.classList.remove('busy')
      this.tether.show(changed ? 'fail' : 'ask')
      this.title.textContent = changed ? '服务器的指纹变了' : '第一次连这台服务器'
      this.lead.textContent = changed
        ? '重装过系统会这样。要是没动过它，可能有人在中间冒充，先别连。'
        : '这是它的指纹，和服务商后台或服务器上看到的一样就没错。以后指纹变了，会先停下来问你。'
      this.print.textContent = print
      this.print.hidden = false
      this.buttons(['返回', () => this.edit()], ['信任并连接', () => { this.trusted = { address, key }; void this.connect() }, changed ? 'ok danger' : 'ok'])
    })
    this.footer.querySelector<HTMLElement>('.ok')!.focus()
  }

  private buttons(back: [string, () => void], go?: [label: string, run?: () => void, className?: string]) {
    const no = el('button', 'key', back[0])
    no.type = 'button'
    no.onclick = back[1]
    this.footer.replaceChildren(no)
    if (!go) return
    const yes = el('button', `key ${go[2] ?? 'ok'}`, go[0])
    if (go[1]) { yes.type = 'button'; yes.onclick = go[1] }
    this.footer.append(yes)
  }

  /** 里面换了东西，窗口平滑地变高变矮 */
  private resize(change: () => void) {
    const { dialog } = this, before = dialog.isConnected ? dialog.offsetHeight : 0
    change()
    const after = dialog.offsetHeight
    if (before && after !== before) dialog.animate({ height: [`${before}px`, `${after}px`] }, { duration: 320, easing: 'cubic-bezier(.16, 1, .3, 1)' })
  }
}

function field(placeholder: string): Field {
  return Object.assign(el('input'), { placeholder, spellcheck: false, autocomplete: 'off' })
}

function labelled(name: string, input: Field) {
  const l = el('label')
  l.append(el('span', '', name), input)
  return l
}
