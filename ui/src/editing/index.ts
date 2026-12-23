// 打字时要认得语言的功能：注释、补括号、缩进、标签、折叠。颜色在 highlight/
import { closeBrackets } from '@codemirror/autocomplete'
import { indentOnInput } from '@codemirror/language'
import { EditorState } from '@codemirror/state'
import { Context } from './context.ts'
import { folding } from './folding.ts'
import { indentation } from './indent-rules.ts'
import { markdown } from './markdown.ts'
import { quotes } from './quotes.ts'
import { rulesOf } from './rules.ts'
import { closeTags } from './tags.ts'

/** language 是 syntax.ts 里的名字，认不出的给空的；path 用来分清同一种语言的不同写法 */
export function editing(language: string, path = '') {
  let rules = rulesOf(language)
  if (!rules) return [closeBrackets()]
  if (language === 'ini' && /\.ini$/i.test(path)) rules = { ...rules, line: ';' } // .conf、.npmrc 这些用 #
  const context = new Context(language, rules)
  return [
    EditorState.languageData.of((state, pos) => {
      const { rules: r } = context.at(state, pos)
      return [{
        commentTokens: { line: r.line, block: r.block && { open: r.block[0], close: r.block[1] } },
        closeBrackets: { brackets: [...r.pairs, ...r.triple.map((q) => q.repeat(3))], stringPrefixes: r.prefixes },
        wordChars: r.word ?? '', ...(r.typed && { indentOnInput: r.typed }),
      }]
    }),
    closeTags(context), quotes(context), closeBrackets(), indentation(context), indentOnInput(), folding(language),
    ...(language === 'markdown' ? [markdown] : []),
  ]
}
