// 某个位置用哪种语言的规则，往前的代码是什么样。都是当场看文字，不等 Worker
import type { EditorState, Line } from '@codemirror/state'
import { languageRegion, type Region, textRegion } from '../highlight/regions.ts'
import { rulesOf, type FullRules } from './rules.ts'
import { scan, type Scan } from './scan.ts'

const FAR = 2000 // 往上最多找多少行

export interface Place { rules: FullRules; language: string; /** 这种语言从哪开始 */ from: number }

/** 文档注释有自己的语言包，@param 这些另有颜色，也整段算文字 */
const isDoc = (language: string) => /^(?:doccomment|jsdoc|luadoc)\b/.test(language)

/** 这个位置在哪段跨行的字符串、注释里面 */
export function textAt(state: EditorState, pos: number): Region | undefined {
  const doc = languageRegion(state, pos, isDoc)
  return doc && doc.from < pos ? doc : textRegion(state, pos)
}

export class Context {
  private language: string
  private root: FullRules

  /** root 是整个文件用的规则，language 是它的名字 */
  constructor(language: string, root: FullRules) {
    this.language = language
    this.root = root
  }

  at(state: EditorState, pos: number): Place {
    const region = languageRegion(state, pos, (name) => !!rulesOf(name))
    return region ? { rules: rulesOf(region.language)!, language: region.language, from: region.from } : { rules: this.root, language: this.language, from: 0 }
  }

  /** 这一行从开头到 to 的代码。前面不归这种语言的、接着上一行的字符串和注释都抹成空格 */
  read(state: EditorState, line: Line, to: number, { rules, from }: Place): Scan {
    const outer = textAt(state, line.from), skip = Math.min(to, Math.max(line.from, from, outer ? outer.to : 0)) - line.from
    const found = scan(line.text.slice(skip, to - line.from), rules)
    return { ...found, code: ' '.repeat(skip) + found.code }
  }

  /** pos 前面最近一个还没关上的括号 */
  opener(state: EditorState, pos: number, place: Place): number | undefined {
    let depth = 0, to = pos
    for (let line = state.doc.lineAt(pos), n = 0; n < FAR; n++) {
      const { code } = this.read(state, line, to, place)
      for (let i = code.length - 1; i >= 0; i--) {
        if (')]}'.includes(code[i]!)) depth++
        else if ('([{'.includes(code[i]!) && !depth--) return line.from + i
      }
      if (line.from <= place.from) return undefined
      line = state.doc.lineAt(line.from - 1)
      to = line.to
    }
    return undefined
  }
}
