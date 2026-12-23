// Deck 的代码配色，只在这里定义，只配黑底。冷光是结构，暖光是人填进去的内容，正在定义的名字最亮
// 分类 → 颜色，后面可以跟字形（bold、italic、underline、line-through）。调色只改这张表
const LOOKS = {
  // 没有分类，标点会自动变暗；text 是明说了的普通字，里面的标点不变
  none: '#CDD3DF',
  text: '#CDD3DF',
  symbol: '#949CAD',
  comment: '#A69A88',
  keyword: '#93A6D1',
  flow: '#69A9FF',
  function: '#5BD0C2',
  type: '#C7B3F0',
  property: '#B3D0F2',
  definition: '#F6F8FF bold',
  string: '#F0B184',
  literal: '#EDD98F',
  // 和 literal 同色，但还算在字符串里（配对括号、输入时要知道）
  escape: '#EDD98F',
  inserted: '#93E2CB',
  deleted: '#F28F94',
  bold: '#F6F8FF bold',
  italic: '#CDD3DF italic',
  strike: '#949CAD line-through',
  link: '#949CAD underline',
} as const
export type Category = keyof typeof LOOKS

/** 官方规则里的叫法算哪一类。找不到就去掉最后一段再找，再没有就当没这条规则 */
const ALSO: Partial<Record<Category, string>> = {
  none: 'embedded', text: 'variable parameter module namespace',
  symbol: 'punctuation operator delimiter keyword.conditional.ternary',
  keyword: 'include variable.builtin', flow: 'keyword.control keyword.return keyword.repeat keyword.conditional keyword.exception conditional repeat exception',
  type: 'constructor tag', property: 'attribute variable.member',
  string: 'character', literal: 'number float boolean constant', escape: 'string.escape',
}

/** 分类在 Worker 和页面之间用序号传，0 是不染 */
export const CATEGORIES = Object.keys(LOOKS) as Category[]
export const PALETTE = Object.values(LOOKS)
const INDEX = new Map(CATEGORIES.flatMap((c, i) => [c, ...(ALSO[c]?.split(' ') ?? [])].map((name) => [name, i])))
export const SYMBOL = CATEGORIES.indexOf('symbol'), TEXT = CATEGORIES.indexOf('text')

/** 规则里的叫法对应第几个分类；不认识的给 undefined */
export function categoryIndex(name: string) {
  for (let key = name; key; key = key.slice(0, Math.max(0, key.lastIndexOf('.')))) {
    const index = INDEX.get(key)
    if (index !== undefined) return index
  }
  return undefined
}

/** 一个分类的颜色，写成 #RRGGBB */
export function colorOf(name: string) {
  const index = categoryIndex(name)
  if (index === undefined) throw new Error(`没有 ${name} 这个分类`)
  return PALETTE[index]!.slice(0, 7)
}

const FONTS: Record<string, string> = { bold: 'font-weight:bold', italic: 'font-style:italic', underline: 'text-decoration:underline', 'line-through': 'text-decoration:line-through' }

/** PALETTE 里的一项写成 CSS */
export function styleOf(look: string) {
  const [color, ...fonts] = look.split(' ')
  return [`color:${color}`, ...fonts.map((f) => FONTS[f])].join(';')
}
