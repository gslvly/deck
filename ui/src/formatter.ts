// 格式化：先用项目自己的工具（在 bridge 那头跑，配置都算数），项目没有就用自带的 prettier
import { indentOf } from './indent'
import { toEditor } from './text-doc'

export interface FormatIO {
  /** 项目里的 prettier 或 gofmt；没有合适的就不给 text */
  format(path: string, text: string): Promise<{ text?: string }>
}

const BUILTIN = /\.(js|jsx|ts|tsx|mjs|cjs|mts|cts|vue|json|jsonc|json5|css|scss|less|html|htm|md|markdown|ya?ml)$/i
export const canFormat = (path: string) => BUILTIN.test(path) || /\.go$/i.test(path)

export async function formatText(io: FormatIO, path: string, text: string) {
  const own = await io.format(path, text)
  return toEditor(own.text ?? (BUILTIN.test(path) ? await builtin(path, text) : text))
}

async function builtin(path: string, text: string) {
  const [prettier, ...plugins] = await Promise.all([
    import('prettier/standalone'), import('prettier/plugins/babel'), import('prettier/plugins/estree'), import('prettier/plugins/typescript'),
    import('prettier/plugins/postcss'), import('prettier/plugins/html'), import('prettier/plugins/markdown'), import('prettier/plugins/yaml'),
  ])
  const unit = indentOf(text), useTabs = unit === '\t'
  return prettier.format(text, { filepath: path, plugins, useTabs, tabWidth: useTabs ? 4 : unit.length })
}
