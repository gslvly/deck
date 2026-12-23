// 在 Node 里用编辑框那套染色代码：从磁盘读语言包
import { readFile } from 'node:fs/promises'
import { Text } from '@codemirror/state'
import { Parser } from 'web-tree-sitter'
import { Document } from '../src/highlight/document.ts'
import { Grammars } from '../src/highlight/grammars.ts'

export const grammars = new Grammars(Parser.init(), (path) => readFile(new URL(`../src/highlight/packs/${path}`, import.meta.url)))
export const openDocument = (language: string, text: string) => new Document(grammars, language, Text.of(text.split('\n')))

/** 嵌套的语言是用到才载入的，算到不再有新的为止 */
export async function colorsOf(document: Document, ranges: { from: number; to: number }[]) {
  for (;;) {
    let late = false
    grammars.onLoad = () => { late = true }
    const runs = document.colors(ranges)
    await grammars.settled()
    if (!late) return runs
  }
}
