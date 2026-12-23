// 编辑框里哪几段是别的语言、哪几段是跨行的字符串和注释。Worker 算好送来，等的时候跟着改动移动
import { StateEffect, StateField, type EditorState } from '@codemirror/state'

/** language 空着的是文字：跨行的字符串、注释 */
export interface Region { from: number; to: number; language: string }

export const setRegions = StateEffect.define<readonly Region[]>()

export const regions = StateField.define<readonly Region[]>({
  create: () => [],
  update(value, tr) {
    for (const e of tr.effects) if (e.is(setRegions)) return e.value
    if (!tr.docChanged || !value.length) return value
    return value.map((r) => ({ ...r, from: tr.changes.mapPos(r.from, -1), to: tr.changes.mapPos(r.to, r.language ? 1 : -1) })).filter((r) => r.from < r.to)
  },
})

const smallest = (state: EditorState, pos: number, want: (r: Region) => boolean) =>
  (state.field(regions, false) ?? []).reduce<Region | undefined>((best, r) =>
    (r.from <= pos && pos < r.to && want(r) && (!best || r.to - r.from <= best.to - best.from) ? r : best), undefined)

/** 这个位置在嵌着的哪一段里，known 说哪些语言认得，不认得的看外面一层 */
export const languageRegion = (state: EditorState, pos: number, known: (language: string) => boolean) =>
  smallest(state, pos, (r) => !!r.language && known(r.language))

/** 这个位置在哪段跨行的字符串、注释里面，正好在开头的不算 */
export const textRegion = (state: EditorState, pos: number) => smallest(state, pos, (r) => !r.language && r.from < pos)
