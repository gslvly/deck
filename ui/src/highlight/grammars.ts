// 载入语言包：语法、颜色规则、嵌套规则。用到才载入，载入一次大家共用
import { Language, Parser, Query } from 'web-tree-sitter'
import { LANGUAGES } from './languages.ts'
import { categoryIndex } from './theme.ts'

export interface Grammar {
  parser: Parser
  colors: Query
  /** 第 i 个规则里的叫法是第几个分类 */
  colorOf: Map<string, number>
  injections: Query | undefined
  regions: Query | undefined
}

/** 按 packs/ 下的路径取文件；页面里走网络，测试里读磁盘 */
export type ReadPack = (path: string) => Promise<Uint8Array>

export class Grammars {
  /** 又有一种语言能用了 */
  onLoad = () => {}
  private ready = new Map<string, Grammar>()
  private loading = new Map<string, Promise<void>>()

  /** init 要在载入第一种语言前做完，是 web-tree-sitter 自己的准备 */
  private init: Promise<void>
  private read: ReadPack

  constructor(init: Promise<void>, read: ReadPack) {
    this.init = init
    this.read = read
  }

  /** 还没载入的先给 undefined，载入好了会叫 onLoad */
  get(name: string) {
    if (!this.loading.has(name)) {
      this.loading.set(name, this.load(name).then((g) => { this.ready.set(name, g); this.onLoad() }, (e) => console.warn(`${name} 的语法没载入`, e)))
    }
    return this.ready.get(name)
  }

  /** 等正在载入的都有结果 */
  async settled() { await Promise.all(this.loading.values()) }

  private async load(name: string): Promise<Grammar> {
    const pack = LANGUAGES[name]!
    const text = async (path: string) => new TextDecoder().decode(await this.read(path))
    const [grammar, injections, regions, ...colors] = await Promise.all([
      this.read(pack.grammar), pack.injections ? text(pack.injections) : '', pack.regions ? text(pack.regions) : '', ...pack.colors.map(text), this.init,
    ])
    const language = await Language.load(grammar), query = new Query(language, colors.filter(Boolean).join('\n'))
    const colorOf = new Map<string, number>()
    for (const capture of query.captureNames) {
      const color = categoryIndex(capture)
      if (color !== undefined) colorOf.set(capture, color)
    }
    return {
      parser: new Parser().setLanguage(language), colors: query, colorOf,
      injections: injections ? new Query(language, injections) : undefined, regions: regions ? new Query(language, regions) : undefined,
    }
  }
}
