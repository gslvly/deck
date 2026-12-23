// 在 Worker 里解析和查颜色，不占打字的线程
import { Parser } from 'web-tree-sitter'
import runtime from 'web-tree-sitter/web-tree-sitter.wasm?url'
import { Desk } from './desk.ts'
import { Grammars } from './grammars.ts'
import type { Request } from './protocol.ts'

const files = import.meta.glob<string>('./packs/**/*.{wasm,scm}', { query: '?url', import: 'default', eager: true })

const grammars = new Grammars(Parser.init({ locateFile: () => runtime }), async (path) => {
  const response = await fetch(files[`./packs/${path}`]!)
  if (!response.ok) throw new Error(`${path}：${response.status}`)
  const data = new Uint8Array(await response.arrayBuffer())
  // 打包时语法压缩过（vite.config.ts），开发时没有
  if (data[0] !== 0x1f || data[1] !== 0x8b) return data
  return new Uint8Array(await new Response(new Blob([data]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer())
})
const desk = new Desk(grammars, (colors) => self.postMessage(colors, { transfer: [colors.runs.buffer] }))
self.onmessage = (e: MessageEvent<Request>) => desk.receive(e.data)
