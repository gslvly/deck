// 按文件名认语言。这里是能认出的全部语言名，和它们的语言包（highlight/languages.ts）、打字规则（editing/rules.ts）用同样的名字
export const LANGS = new Set(`
  bat c cpp csharp css dart diff docker dotenv go graphql groovy html ini java javascript json jsx kotlin less lua make
  markdown nginx php powershell properties proto python ruby rust scss shellscript sql swift toml tsx typescript vue xml
  yaml
`.trim().split(/\s+/))

/** 后缀和语言名不一样的 */
const EXTENSIONS: Record<string, string> = {
  bash: 'shellscript', cc: 'cpp', cfg: 'ini', cjs: 'javascript', cmd: 'bat', conf: 'ini', cs: 'csharp', cts: 'typescript', cxx: 'cpp',
  gql: 'graphql', gradle: 'groovy', h: 'c', hpp: 'cpp', htm: 'html', js: 'javascript', json5: 'json', jsonc: 'json', kt: 'kotlin', kts: 'kotlin',
  markdown: 'markdown', md: 'markdown', mjs: 'javascript', mk: 'make', mts: 'typescript', patch: 'diff', ps1: 'powershell', py: 'python',
  rb: 'ruby', rs: 'rust', sh: 'shellscript', svg: 'xml', ts: 'typescript', wxml: 'html', wxss: 'css', yml: 'yaml', zsh: 'shellscript',
}
const NAMES: [RegExp, string][] = [
  [/^(dockerfile|containerfile)(\.|$)|\.dockerfile$/, 'docker'],
  [/^(gnu)?makefile$/, 'make'],
  [/^\.env(\.|$)/, 'dotenv'],
  [/^\.(bashrc|zshrc|profile|bash_profile|zprofile|zshenv)$/, 'shellscript'],
  [/^\.(npmrc|editorconfig|gitconfig)$/, 'ini'],
  [/^\.(prettierrc|babelrc|eslintrc)$/, 'json'],
  [/^nginx.*\.conf$/, 'nginx'],
  [/^go\.mod$/, 'go'],
]

/** 按文件名认语言，认不出给空的 */
export function languageOf(path: string) {
  const name = path.slice(path.lastIndexOf('/') + 1).toLowerCase()
  const special = NAMES.find(([re]) => re.test(name))
  if (special) return special[1]
  const ext = /\.([^.]+)$/.exec(name)?.[1] ?? ''
  return Object.hasOwn(EXTENSIONS, ext) ? EXTENSIONS[ext]! : LANGS.has(ext) ? ext : ''
}
