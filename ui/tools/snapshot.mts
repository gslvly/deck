// 把一段代码的染色写成人能看懂的字：每行代码下面列出哪个词算哪一类。记分类不记颜色，调色时不会变
// 用法（在 ui/ 下）：node tools/snapshot.mts <文件>...            打印出来看
//                   node tools/snapshot.mts --write [样例名]...  存成 test/snapshots 里的标准，不写名字就全部重存
import { mkdirSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { parseArgs } from 'node:util'
import { CATEGORIES, SYMBOL } from '../src/highlight/theme.ts'
import { languageOf } from '../src/syntax.ts'
import { colorsOf, openDocument } from './packs-node.mts'

export const SAMPLES = new URL('../test/samples/', import.meta.url), SNAPSHOTS = new URL('../test/snapshots/', import.meta.url)

/** 标点不列，没有分类的词列成 text */
export async function snapshot(file: string, text: string) {
  const language = languageOf(file), document = openDocument(language, text), runs = await colorsOf(document, [{ from: 0, to: text.length }])
  document.destroy()
  if (!runs) throw new Error(`${file} 认不出语言，或者没有语言包`)
  const looks = new Uint8Array(text.length), out: string[] = []
  for (let i = 0; i < runs.length; i += 3) looks.fill(runs[i + 2]!, runs[i]!, runs[i + 1]!)
  let start = 0
  for (const line of text.split('\n')) {
    const words: string[] = []
    for (let i = 0, from = 0; i < line.length; from = i) {
      const look = looks[start + from]!
      while (i < line.length && looks[start + i] === look) i++
      const piece = line.slice(from, i)
      if (look === SYMBOL) continue
      if (look) { if (piece.trim()) words.push(`${CATEGORIES[look]}[${piece.trim()}]`) } else for (const [word] of piece.matchAll(/[\p{L}\p{N}_$]+/gu)) words.push(`text[${word}]`)
    }
    out.push(line.trimEnd())
    if (words.length) out.push(`    ▸ ${words.join(' ')}`)
    start += line.length + 1
  }
  return out.join('\n').trimEnd() + '\n'
}

if (import.meta.main) {
  const { values, positionals } = parseArgs({ allowPositionals: true, options: { write: { type: 'boolean' } } })
  if (values.write) {
    mkdirSync(SNAPSHOTS, { recursive: true })
    for (const name of positionals.length ? positionals : readdirSync(SAMPLES)) writeFileSync(new URL(`${name}.txt`, SNAPSHOTS), await snapshot(name, readFileSync(new URL(name, SAMPLES), 'utf8')))
  } else for (const file of positionals) console.log(await snapshot(file, readFileSync(file, 'utf8').replace(/\r\n?/g, '\n')))
}
