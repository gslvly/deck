// 正在编辑的一个文本文件：改没改过、存回去、磁盘上被别处改了怎么办。不碰界面，能单独测
export interface Stamp { mtime: number; size: number }
export interface FileRead extends Stamp { path: string; real_path?: string; truncated: boolean; binary: boolean; invalid_utf8?: boolean; text?: string; data?: string }
export interface FileIO {
  /** 文件没了返回 null */
  stamp(path: string): Promise<Stamp | null>
  read(path: string): Promise<FileRead>
  /** expect 是上次读到的样子，磁盘上不一样就不写、报 conflict；不给就直接写 */
  save(path: string, text: string, expect?: Stamp): Promise<Stamp & { conflict?: boolean }>
}

/** 只读到开头一段的、不是 UTF-8 的，存回去会毁掉原文件 */
export const editable = (f: FileRead) => !f.binary && !f.truncated && !f.invalid_utf8

const BOM = '\uFEFF'
/** 输入框里换行只有 \n，也不该看见 BOM */
export const toEditor = (raw: string) => (raw.startsWith(BOM) ? raw.slice(1) : raw).replace(/\r\n?/g, '\n')

/** 把输入框里的内容还原成文件原来的换行和 BOM。没动过的行保持各自的换行，新的行用文件里最多的那种 */
export function toDisk(raw: string, text: string) {
  const bom = raw.startsWith(BOM) ? BOM : ''
  if (!raw.includes('\r')) return bom + text
  const ends = raw.match(/\r\n|\r|\n/g)!
  const count = (e: string) => ends.filter((x) => x === e).length
  const main = ['\r\n', '\n', '\r'].reduce((a, b) => (count(b) > count(a) ? b : a))
  const old = toEditor(raw).split('\n'), lines = text.split('\n')
  const shorter = Math.min(old.length, lines.length)
  let head = 0, tail = 0
  while (head < shorter && old[head] === lines[head]) head++
  while (tail < shorter - head && old.at(-1 - tail) === lines.at(-1 - tail)) tail++
  return bom + lines.map((line, i) => {
    const left = lines.length - 1 - i // 后面还有几行
    if (!left) return line
    return line + ((i < head ? ends[i] : left <= tail && ends.length - left >= head ? ends.at(-left) : undefined) ?? main)
  }).join('')
}

export class TextDoc {
  /** 改了名由外层换掉 */
  path: string
  /** 输入框里的内容，由外层随时更新 */
  text = ''
  /** 有没保存的修改时，磁盘上的文件是不是被别处改了、删了 */
  disk: 'same' | 'changed' | 'gone' = 'same'
  /** text 换成了磁盘上的新内容 */
  onReload = () => {}
  /** dirty 或 disk 可能变了 */
  onState = () => {}
  /** 磁盘上换成了不能编辑的内容 */
  onUneditable = () => {}
  private io: FileIO
  private raw = ''
  private base = ''
  private stamp: Stamp = { mtime: 0, size: 0 }
  private tail: Promise<unknown> = Promise.resolve()

  constructor(io: FileIO, file: FileRead) {
    this.io = io
    this.path = file.path
    this.adopt(file)
  }

  get dirty() { return this.text !== this.base }

  /** 看看磁盘上变了没有：没改过就跟着换，改过就只记下来，不动用户的内容 */
  sync() { return this.queue(() => this.check()) }

  /** 丢掉修改，换成磁盘上的内容 */
  revert() {
    return this.queue(async () => {
      const file = await this.io.read(this.path)
      if (!editable(file)) return this.onUneditable()
      this.adopt(file)
      this.onState()
    })
  }

  /** 返回存好了没有；没存好时看 disk 是为什么。force 表示不管磁盘上变成了什么都写 */
  save(force = false) {
    return this.queue(async () => {
      for (let tries = 0; tries < 3; tries++) {
        if (!force && !this.dirty && this.disk === 'same') return true
        const { text } = this, raw = toDisk(this.raw, text)
        const { conflict, mtime, size } = await this.io.save(this.path, raw, force ? undefined : this.stamp)
        if (!conflict) {
          Object.assign(this, { raw, base: text, stamp: { mtime, size }, disk: 'same' })
          this.onState()
          return true
        }
        await this.check()
        if (this.disk !== 'same') return false
        // 只是时间变了，内容没变：按新的时间再存一次
      }
      throw new Error('文件一直在变')
    })
  }

  /** 读和写排队做，免得把自己刚存的当成别处改的 */
  private queue<T>(fn: () => Promise<T>): Promise<T> {
    const done = this.tail.then(fn)
    this.tail = done.catch(() => {})
    return done
  }

  private async check() {
    const now = await this.io.stamp(this.path)
    if (!now) this.disk = 'gone'
    else if (this.disk === 'same' && now.mtime === this.stamp.mtime && now.size === this.stamp.size) return
    else {
      const file = await this.io.read(this.path)
      if (!editable(file)) {
        if (!this.dirty) return this.onUneditable()
        this.disk = 'changed'
      } else if (!this.dirty || file.text === this.raw || toEditor(file.text ?? '') === this.text) this.adopt(file, file.text === this.raw)
      else this.disk = 'changed'
    }
    this.onState()
  }

  /** keep：磁盘上的内容没变，只更新时间，修改留着 */
  private adopt({ text: raw = '', mtime, size }: FileRead, keep = false) {
    this.stamp = { mtime, size }
    this.disk = 'same'
    if (keep) return
    const old = this.text
    this.raw = raw
    this.text = this.base = toEditor(raw)
    if (this.text !== old) this.onReload()
  }
}
