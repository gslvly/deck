/** 看文件自己用什么缩进：制表符，或者几个空格。看不出来就 2 个空格 */
export function indentOf(text: string) {
  const votes = new Map<string, number>()
  let last = 0, seen = 0
  for (const [, space, next] of text.matchAll(/^([ \t]*)(\S)/gm)) {
    if (seen++ > 2000) break
    if (next === '*') continue // 块注释里对齐用的空格不算
    const deeper = space!.length - last
    last = space!.length
    const unit = space!.startsWith('\t') ? '\t' : deeper > 1 && deeper <= 8 ? ' '.repeat(deeper) : ''
    if (unit) votes.set(unit, (votes.get(unit) ?? 0) + 1)
  }
  return [...votes].reduce((a, b) => (b[1] > a[1] ? b : a), ['  ', 0])[0]
}
