// 右侧的文件预览：打开、编辑、保存，离开前确认。一次只开一个文件，切换工作台、机器时都留着
import { fileIcon } from './file-icons'
import { canFormat, formatText } from './formatter'
import { iconButton, setIcon } from './icons'
import { base, el } from './label'
import { burst, morph } from './light/dust'
import { MarkdownView } from './markdown'
import { Notice } from './notice'
import type { RemoteFiles } from './remote-files'
import { editable, TextDoc, toEditor, type FileRead, type Stamp } from './text-doc'
import { TextEditor } from './text-editor'
import type { DirWatch } from './watch'
import { WidthHandle } from './width-handle'
import { command, keyName } from './platform'

const IMAGES: Record<string, string> = {
  png: 'image/png', jpg: 'image/jpeg', jpeg: 'image/jpeg', gif: 'image/gif', webp: 'image/webp',
  bmp: 'image/bmp', ico: 'image/x-icon', avif: 'image/avif', svg: 'image/svg+xml',
}
const extension = (path: string) => /\.([^./]+)$/.exec(path)?.[1]?.toLowerCase() ?? ''
const parent = (path: string) => path.slice(0, path.lastIndexOf('/')) || '/'
const size = (n: number) => (n < 1024 ? `${n} 字节` : n < 1 << 20 ? `${(n / 1024).toFixed(1)} KB` : `${(n / (1 << 20)).toFixed(1)} MB`)

/** 文件在哪台机器上 */
export interface Source { line: { machine: string }; files: RemoteFiles; watch: DirWatch }

export class FilePreview {
  readonly el = el('aside', 'preview screen')
  onClose = () => {}
  /** 有没保存的修改时给出路径，没有了给空的 */
  onUnsaved = (_path: string, _machine: string) => {}
  /** 换到了别的机器上的文件，外层来标明是哪台 */
  onSource = () => {}
  onWidth = (_w: number) => {}

  private icon: Element = fileIcon('')
  private name = el('span', 'name')
  private hint = el('span', 'hint')
  private badge = el('span', 'badge')
  private toggle = iconButton('edit', '编辑', { say: true })
  private formatButton = iconButton('format', '格式化', { say: true, keys: 'Shift+Alt+F' })
  /** 有没保存的修改时才出来：平时是一颗暖色的点，鼠标放上去变成对勾 */
  private saveButton = iconButton('check', '保存', { say: true, keys: keyName('S'), className: 'save' })
  private notice = new Notice()
  private body = el('div', 'content')
  private handle: WidthHandle

  private source?: Source
  private path = ''
  private extraWatch = ''
  private seq = 0
  private doc?: TextDoc
  private view?: TextEditor | MarkdownView
  /** 不能编辑的文件，靠它看变了没有 */
  private stamp?: Stamp
  /** 不能编辑的文本，和不能编辑的原因 */
  private content = ''
  private info = ''
  private error = ''
  /** 等用户决定要不要保存，之后做什么 */
  private leaving?: () => void
  private saving: Promise<void> = Promise.resolve()
  /** 有没保存的，在哪台机器上 */
  private unsaved?: string
  /** 正在存。这时候变成「没改过」就是存好了 */
  private storing = false
  private changed = () => void this.refresh()

  constructor(private openUrl: (url: string) => void) {
    this.el.hidden = true
    this.handle = new WidthHandle(this.el, (w) => this.onWidth(w))
    const close = iconButton('close', '关闭', { keys: 'Esc', className: 'close' })
    const header = el('header')
    this.badge.hidden = true
    header.append(this.icon, this.name, this.hint, this.badge, this.saveButton, this.toggle, this.formatButton, close)
    this.el.append(this.handle.el, header, this.notice.el, this.body)
    // 点按钮不抢编辑框的焦点
    for (const x of [header, this.notice.el]) x.onmousedown = (e) => e.preventDefault()
    close.onclick = () => void this.close()
    this.saveButton.onclick = () => void this.save()
    this.formatButton.onclick = () => void this.format()
    this.toggle.onclick = () => this.show(this.view instanceof MarkdownView ? 'text' : 'markdown')
    this.el.onkeydown = (e) => this.key(e)
  }

  get focused() { return this.el.contains(document.activeElement) }

  /** 上次拖成的宽度，0 是没拖过 */
  resize(width: number) { this.handle.set(width) }

  /** focus：打开后直接能打字，刚新建的用 */
  async open(source: Source, path: string, anchor = '', focus = false) {
    if (path !== this.path || source !== this.source) return this.leave(() => void this.load(source, path, anchor, focus || this.focused))
    this.leaving = undefined
    if (anchor && this.view instanceof MarkdownView) this.view.jump(anchor)
    await this.refresh()
  }

  close() { return this.leave(() => this.shut()) }

  /** 要和一台机器断开了：开着它的文件就先收起来，没保存的先问，问完了才 then */
  release(machine: string, then: () => void) {
    if (this.machine !== machine) return then()
    void this.leave(() => { this.shut(); then() })
  }

  /** 一台机器已经从窗口里去掉了。没保存的修改留着，连回来还能存 */
  lost(machine: string) { if (this.machine === machine && !this.doc?.dirty) this.shut() }

  /** 一个文件或文件夹从 from 改名成了 to：开着的是它，或在它里面，就跟过去。没保存的修改还在 */
  follow(machine: string, from: string, to: string) {
    if (this.machine !== machine || (this.path !== from && !this.path.startsWith(`${from}/`))) return
    const source = this.source!, old = this.path, path = to + old.slice(from.length)
    const { doc, view } = this, kind = extension(path) !== extension(old)
    if (!this.stamp || (kind && !doc?.dirty)) return void this.load(source, path) // 还没读到，或换了一种文件，重新打开
    if (parent(path) !== parent(old)) {
      source.watch.remove(parent(old), this.changed)
      source.watch.add(parent(path), this.changed)
    }
    this.path = path
    if (doc) doc.path = path
    this.head()
    if (view && (kind || view instanceof MarkdownView)) { // 语言、文档里的相对路径都跟着路径走
      const { scroll } = view
      this.show(view instanceof MarkdownView && !kind ? 'markdown' : 'text')
      this.view!.scroll = scroll
    }
    if (this.unsaved !== undefined) this.onUnsaved(path, machine)
    this.render()
    void this.refresh() // 可能已经当成被删了
  }

  /** 开着的文件在哪台机器上，没开着就没有 */
  get machine() { return this.path ? this.source?.line.machine : undefined }

  /** 标明是哪台机器上的 */
  mark(tag?: HTMLElement) {
    this.badge.hidden = !tag
    this.badge.replaceChildren(...(tag ? [tag] : []))
  }

  private shut() {
    this.reset('')
    this.el.hidden = true
    this.onClose()
  }

  /** 看看磁盘上变了没有 */
  sync() { if (this.path) void this.refresh() }

  private async leave(then: () => void) {
    const seq = ++this.seq
    // 刚按了 Ctrl+S 还没存完，等它
    await this.saving
    if (seq !== this.seq) return
    if (!this.doc?.dirty) return then()
    this.leaving = then
    this.render()
  }

  private reset(path: string, source?: Source) {
    this.seq++
    if (this.path) this.source!.watch.remove(parent(this.path), this.changed)
    if (this.extraWatch) this.source!.watch.remove(this.extraWatch, this.changed)
    this.extraWatch = ''
    this.path = path
    this.source = source
    this.drop()
    this.doc = this.view = this.stamp = this.leaving = undefined
    this.info = this.error = ''
    this.body.replaceChildren()
    this.render()
  }

  private async load(source: Source, path: string, anchor = '', focus = this.focused) {
    const before = path === this.path && source === this.source ? { markdown: this.view instanceof MarkdownView, scroll: this.view?.scroll ?? 0 } : undefined
    this.reset(path, source)
    this.onSource()
    this.el.hidden = false
    this.head()
    source.watch.add(parent(path), this.changed) // 先盯着再读，中间的变化不会漏
    const { seq } = this
    const mime = IMAGES[extension(path)]
    try {
      const file = await (mime ? source.files.readRaw(path) : source.files.read(path))
      if (seq !== this.seq) return
      const realDir = file.real_path ? parent(file.real_path) : ''
      if (realDir && realDir !== parent(path)) {
        this.extraWatch = realDir
        source.watch.add(realDir, this.changed)
      }
      this.stamp = file
      if (mime) this.showImage(file, mime)
      else if (file.binary) this.message(`二进制文件，${size(file.size)}，不能预览`)
      else this.showText(file, before?.markdown ?? (!!file.text && /^(md|markdown)$/.test(extension(path)))) // 空的渲染出来什么都没有，直接编辑
    } catch (e) {
      if (seq !== this.seq) return
      this.message(`打不开：${(e as Error).message}`)
    }
    if (before && this.view) this.view.scroll = before.scroll
    if (anchor && this.view instanceof MarkdownView) this.view.jump(anchor)
    if (focus) this.view?.focus()
    this.render()
  }

  /** 顶上的图标、名字和位置 */
  private head() {
    const { path } = this, icon = fileIcon(base(path))
    this.icon.replaceWith(icon)
    this.icon = icon
    this.name.textContent = base(path)
    this.hint.textContent = parent(path)
    this.name.title = this.hint.title = path
  }

  private message(text: string) { this.body.replaceChildren(el('p', 'message', text)) }

  private showImage(file: FileRead, mime: string) {
    if (file.truncated) return this.message(`图片太大（${size(file.size)}），不能预览`)
    const img = Object.assign(el('img'), { src: `data:${mime};base64,${file.data ?? ''}` })
    img.onerror = () => this.message('图片显示不出来，文件可能坏了')
    const box = el('div', 'image')
    box.append(img)
    this.body.replaceChildren(box)
  }

  private showText(file: FileRead, markdown: boolean) {
    const source = this.source!
    if (editable(file)) {
      const doc = this.doc = new TextDoc(source.files, { ...file, path: this.path })
      doc.onState = () => { if (doc === this.doc) this.render() }
      doc.onReload = () => { if (doc === this.doc) this.view?.set(doc.text) }
      doc.onUneditable = () => { if (doc === this.doc) void this.load(source, this.path) }
    } else {
      this.info = file.truncated ? `文件有 ${size(file.size)}，只显示开头，不能编辑` : '不是 UTF-8 编码，不能编辑'
    }
    this.content = toEditor(file.text ?? '')
    this.show(markdown ? 'markdown' : 'text')
  }

  /** 源码和渲染来回切，没保存的修改都在 */
  private show(as: 'text' | 'markdown') {
    const { doc, focused } = this, source = this.source!
    const text = doc?.text ?? this.content
    this.drop()
    if (as === 'markdown') {
      const view = this.view = new MarkdownView(parent(this.path), {
        image: async (path) => {
          const mime = IMAGES[extension(path)]
          return mime ? `data:${mime};base64,${(await source.files.readRaw(path)).data ?? ''}` : ''
        },
        openFile: (path, anchor) => void this.open(source, path, anchor),
        openUrl: this.openUrl,
      })
      view.set(text)
    } else {
      const view = this.view = new TextEditor(this.path, text, !doc)
      view.onInput = (value) => {
        if (!doc) return
        doc.text = value
        this.leaving = undefined // 接着改，就是不走了
        this.error = ''
        this.render()
      }
    }
    this.body.replaceChildren(this.view.el)
    if (focused) this.view.focus()
    this.render()
  }

  /** 换掉之前的，停掉它后台的事 */
  private drop() { this.view?.destroy() }

  private async format() {
    const { doc, view } = this
    if (!doc || !(view instanceof TextEditor)) return
    const { text } = doc
    let next = text, error = ''
    try {
      if (!canFormat(this.path)) throw new Error('这种文件没有格式化工具')
      next = await formatText(this.source!.files, this.path, text)
    } catch (e) {
      error = `没有格式化：${(e as Error).message.split('\n')[0]}`
    }
    if (view !== this.view || doc.text !== text) return // 等的时候换了文件或接着打字了，不去盖
    view.replace(next)
    this.error = error
    this.render()
  }

  private save(force = false) {
    const { doc } = this
    if (!doc) return Promise.resolve()
    this.storing = true
    return this.saving = doc.save(force).then(() => '', (e: Error) => `没有保存：${e.message}`).then((error) => {
      this.storing = false
      if (doc !== this.doc) return
      this.error = error
      this.render()
    })
  }

  private async refresh() {
    const { doc, seq, path } = this, source = this.source!
    try {
      if (doc) return await doc.sync()
      const now = await source.files.stamp(path)
      if (seq === this.seq && (now?.mtime !== this.stamp?.mtime || now?.size !== this.stamp?.size)) await this.load(source, path)
    } catch (e) {
      console.warn('看不了文件变没变', e) // 断线了，重新连上后会再来
    }
  }

  private render() {
    const { doc } = this, dirty = !!doc?.dirty
    if (!dirty && !this.saveButton.hidden) this.settle()
    this.saveButton.hidden = !dirty
    this.formatButton.hidden = !doc || !(this.view instanceof TextEditor) || !canFormat(this.path)
    this.toggle.hidden = !this.view || !/^(md|markdown)$/.test(extension(this.path))
    const [icon, label] = this.view instanceof MarkdownView ? (doc ? ['edit', '编辑'] as const : ['source', '源码'] as const) : ['render', '渲染'] as const
    if (this.toggle.ariaLabel !== label) {
      const drawing = this.toggle.firstElementChild as SVGSVGElement, change = () => setIcon(drawing, icon)
      if (this.toggle.offsetParent) void morph(drawing, change)
      else change()
    }
    this.toggle.lastElementChild!.textContent = this.toggle.title = this.toggle.ariaLabel = label
    this.renderNotice()
    if (dirty === (this.unsaved !== undefined)) return
    const machine = this.unsaved ?? this.machine ?? ''
    this.unsaved = dirty ? machine : undefined
    this.onUnsaved(dirty ? this.path : '', machine)
  }

  /** 没有要保存的了：那颗暖色的点崩开。存好的是绿的，撤销、不要了的是灰的 */
  private settle() {
    const { left, top, width, height } = this.saveButton.getBoundingClientRect()
    if (width) void burst({ x: left + Math.min(width, 28) / 2, y: top + height / 2 }, { color: getComputedStyle(this.el).getPropertyValue(this.storing ? '--good' : '--dim') })
  }

  private renderNotice() {
    const { doc, leaving } = this
    const reload = () => void doc!.revert().catch((e: Error) => { this.error = `载入失败：${e.message}`; this.render() })
    if (leaving && doc?.dirty) {
      this.notice.show(`${base(this.path)} 改了还没保存`, [
        ['保存', () => void this.save().then(() => { if (this.leaving === leaving && !doc.dirty) leaving(); else this.stay() })],
        ['不保存', leaving],
        ['取消', () => this.stay()],
      ])
    } else if (this.error) this.notice.show(this.error, [['知道了', () => { this.error = ''; this.render() }]])
    else if (doc?.disk === 'changed') this.notice.show('这个文件在别处被改过，和你的修改冲突', [['载入磁盘上的', reload], ['用我的覆盖', () => void this.save(true)]])
    else if (doc?.disk === 'gone') this.notice.show('这个文件已经被删除或移走', [['重新创建', () => void this.save(true)]])
    else this.notice.show(this.info)
  }

  private stay() {
    this.leaving = undefined
    this.render()
  }

  private key(e: KeyboardEvent) {
    if (e.isComposing || e.defaultPrevented) return // 编辑框用掉的键，比如 Esc 关查找
    if (command(e) && e.code === 'KeyS') void this.save()
    else if (e.shiftKey && e.altKey && !e.ctrlKey && e.code === 'KeyF') void this.format()
    else if (e.key === 'Escape') { if (this.leaving) this.stay(); else void this.close() }
    else return
    e.preventDefault()
  }
}
