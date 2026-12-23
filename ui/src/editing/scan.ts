// 只看一行，分出哪些是代码，哪些是字符串和注释。要马上有结果，等不了 Worker；跨行的由外层先说明
import type { FullRules } from './rules.ts'

export interface Scan {
  /** 注释抹成空格，字符串和正则抹成下划线，长度不变 */
  code: string
  /** 停下时还在哪种引号里，不在就是空的 */
  quote: string
  /** 停下时在哪种注释里 */
  comment: '' | 'line' | 'block'
  /** 正好在停下的地方结束的字符串，用的哪种引号 */
  ended: string
}

const LONGEST = 5000 // 压成一行的文件，太长的不看
const CHAR = /'(?:\\[^']+|[^\\'])'/y
const REGEX = /\/(?![*/])(?:\\.|\[(?:\\.|[^\]\\])*\]|[^/\\[])+\//y

export function scan(text: string, rules: FullRules): Scan {
  if (text.length > LONGEST) return { code: text, quote: '', comment: '', ended: '' }
  const { line, block, strings, raw } = rules
  let code = '', quote = '', comment: Scan['comment'] = '', ended = ''
  const at = (sticky: RegExp, i: number) => { sticky.lastIndex = i; return sticky.exec(text)?.[0].length ?? 0 }
  for (let i = 0; i < text.length;) {
    const ch = text[i]!, start = i
    let isCode = false, blank = '_'
    ended = ''
    if (block && text.startsWith(block[0], i)) {
      const end = text.indexOf(block[1], i + block[0].length)
      comment = end < 0 ? 'block' : ''
      blank = ' '
      i = comment ? text.length : end + block[1].length
    } else if (line && text.startsWith(line, i) && (line !== '#' || !i || /[\s;]/.test(text[i - 1]!))) { // $#、a#b 里的不是注释
      comment = 'line'
      blank = ' '
      i = text.length
    } else if (strings.includes(ch)) {
      const mark = rules.triple.includes(ch) && text.startsWith(ch.repeat(3), i) ? ch.repeat(3) : ch, escapes = !raw.includes(ch)
      for (i += mark.length; i < text.length && !text.startsWith(mark, i);) i += escapes && text[i] === '\\' ? 2 : 1
      if (i < text.length) { i += mark.length; ended = ch } else { i = text.length; quote = ch }
    } else if (ch === "'" && at(CHAR, i)) i += at(CHAR, i) // Rust 的 'a 不是字符串，'{' 是
    else if (ch === '/' && rules.regex && /(^|[(,=:[!&|?{};+]|=>|\breturn)\s*$/.test(code) && at(REGEX, i)) i += at(REGEX, i)
    else { isCode = true; i++ }
    code += isCode ? ch : blank.repeat(i - start)
  }
  return { code, quote, comment, ended }
}
