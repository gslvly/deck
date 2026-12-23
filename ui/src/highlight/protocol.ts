// 页面和 Worker 之间说的话。id 是哪个编辑框，version 是改到第几次
import type { Range } from './document.ts'
import type { Region } from './regions.ts'

export type Request =
  | { type: 'open'; id: number; language: string; text: string }
  /** changes 是 CodeMirror 的 ChangeSet.toJSON() */
  | { type: 'change'; id: number; version: number; changes: unknown }
  /** 现在看得见哪几段、光标在哪、第一个光标那行的开头 */
  | { type: 'view'; id: number; ranges: Range[]; cursors: number[]; line: number }
  | { type: 'close'; id: number }

/** runs 每三个数一项：从哪、到哪、第几个分类；regions 是看得见的地方嵌着的别的语言；pairs 是光标旁边配对的括号 */
export interface Colors { id: number; version: number; runs: Uint32Array; regions: Region[]; pairs: [number, number][] }
