// 有哪些语言包。加一种语言：文件放进 packs/，在这里登记一条，来源和许可证记到 packs/README.md。认文件名在 ../syntax.ts，注释符号和缩进在 ../editing/rules.ts
export interface LanguagePack {
  /** 语法，packs/ 下的路径，后面几项也是 */
  grammar: string
  /** 颜色规则，按顺序接成一份，同一个词听后面的 */
  colors: string[]
  /** 哪些地方嵌着别的语言。同一处有几条规则时听后面的，那种语言没有登记就退回前一条 */
  injections?: string
  /** 同一种语言里打字规则不一样的地方，分类名是 editing/rules.ts 里的名字 */
  regions?: string
}

export const LANGUAGES: Record<string, LanguagePack> = {
  // #define 的内容，只嵌在 C、C++ 里用
  cmacro: { grammar: 'cmacro/grammar.wasm', colors: ['cmacro/deck.scm'] },
  // 文档注释里的标记，只嵌在别的语言里用
  doccomment: { grammar: 'doccomment/grammar.wasm', colors: ['doccomment/deck.scm'] },
  'doccomment-php': { grammar: 'doccomment/grammar.wasm', colors: ['doccomment/deck.scm', 'doccomment/php.scm'] },
  c: { grammar: 'c/grammar.wasm', colors: ['c/official.scm', 'c/deck.scm', 'c/c-only.scm'], injections: 'c/injections.scm' },
  cpp: { grammar: 'cpp/grammar.wasm', colors: ['c/official.scm', 'cpp/official.scm', 'c/deck.scm', 'cpp/deck.scm'], injections: 'cpp/injections.scm' },
  csharp: { grammar: 'csharp/grammar.wasm', colors: ['csharp/official.scm', 'csharp/deck.scm'], injections: 'csharp/injections.scm' },
  dart: { grammar: 'dart/grammar.wasm', colors: ['dart/official.scm', 'dart/deck.scm'], injections: 'dart/injections.scm' },
  graphql: { grammar: 'graphql/grammar.wasm', colors: ['graphql/official.scm', 'graphql/deck.scm'] },
  groovy: { grammar: 'groovy/grammar.wasm', colors: ['groovy/official.scm', 'groovy/deck.scm'] },
  java: { grammar: 'java/grammar.wasm', colors: ['java/official.scm', 'java/deck.scm'], injections: 'java/injections.scm' },
  kotlin: { grammar: 'kotlin/grammar.wasm', colors: ['kotlin/official.scm', 'kotlin/deck.scm'], injections: 'kotlin/injections.scm' },
  php: { grammar: 'php/grammar.wasm', colors: ['php/official.scm', 'php/deck.scm'], injections: 'php/injections.scm' },
  proto: { grammar: 'proto/grammar.wasm', colors: ['proto/official.scm', 'proto/deck.scm'] },
  rust: { grammar: 'rust/grammar.wasm', colors: ['rust/official.scm', 'rust/deck.scm'] },
  swift: { grammar: 'swift/grammar.wasm', colors: ['swift/official.scm', 'swift/deck.scm'] },
  bat: { grammar: 'bat/grammar.wasm', colors: ['bat/deck.scm'] },
  docker: { grammar: 'docker/grammar.wasm', colors: ['docker/deck.scm'] },
  dotenv: { grammar: 'dotenv/grammar.wasm', colors: ['dotenv/deck.scm'] },
  ini: { grammar: 'ini/grammar.wasm', colors: ['ini/deck.scm'] },
  jsdoc: { grammar: 'jsdoc/grammar.wasm', colors: ['jsdoc/deck.scm'] },
  json: { grammar: 'json/grammar.wasm', colors: ['json/deck.scm'] },
  lua: { grammar: 'lua/grammar.wasm', colors: ['lua/deck.scm'], injections: 'lua/injections.scm' },
  luadoc: { grammar: 'luadoc/grammar.wasm', colors: ['luadoc/deck.scm'] },
  make: { grammar: 'make/grammar.wasm', colors: ['make/deck.scm'] },
  nginx: { grammar: 'nginx/grammar.wasm', colors: ['nginx/deck.scm'], injections: 'nginx/injections.scm' },
  powershell: { grammar: 'powershell/grammar.wasm', colors: ['powershell/deck.scm'] },
  properties: { grammar: 'properties/grammar.wasm', colors: ['properties/deck.scm'] },
  python: { grammar: 'python/grammar.wasm', colors: ['python/deck.scm'] },
  ruby: { grammar: 'ruby/grammar.wasm', colors: ['ruby/deck.scm'] },
  shellscript: { grammar: 'shellscript/grammar.wasm', colors: ['shellscript/deck.scm'] },
  toml: { grammar: 'toml/grammar.wasm', colors: ['toml/deck.scm'] },
  yaml: { grammar: 'yaml/grammar.wasm', colors: ['yaml/deck.scm'] },
  diff: { grammar: 'diff/grammar.wasm', colors: ['diff/deck.scm'] },
  html: { grammar: 'html/grammar.wasm', colors: ['html/official.scm', 'html/deck.scm'], injections: 'html/injections.scm' },
  jsx: { grammar: 'javascript/grammar.wasm', colors: ['javascript/official.scm', 'javascript/official-jsx.scm', 'javascript/deck.scm', 'javascript/jsx.scm'], injections: 'javascript/injections.scm', regions: 'javascript/regions.scm' },
  less: { grammar: 'less/grammar.wasm', colors: ['less/deck.scm'] },
  markdown: { grammar: 'markdown/grammar.wasm', colors: ['markdown/deck.scm'], injections: 'markdown/injections.scm' },
  'markdown-inline': { grammar: 'markdown-inline/grammar.wasm', colors: ['markdown-inline/deck.scm'], injections: 'markdown-inline/injections.scm' },
  sql: { grammar: 'sql/grammar.wasm', colors: ['sql/deck.scm'] },
  tsx: {
    grammar: 'tsx/grammar.wasm', injections: 'javascript/injections.scm', regions: 'javascript/regions.scm',
    colors: ['javascript/official.scm', 'typescript/official.scm', 'javascript/official-jsx.scm', 'javascript/deck.scm', 'typescript/deck.scm', 'javascript/jsx.scm'],
  },
  xml: { grammar: 'xml/grammar.wasm', colors: ['xml/official.scm', 'xml/deck.scm'] },
  css: { grammar: 'css/grammar.wasm', colors: ['css/official.scm', 'css/deck.scm'] },
  go: { grammar: 'go/grammar.wasm', colors: ['go/deck.scm'] },
  javascript: { grammar: 'javascript/grammar.wasm', colors: ['javascript/official.scm', 'javascript/official-jsx.scm', 'javascript/deck.scm', 'javascript/jsx.scm'], injections: 'javascript/injections.scm', regions: 'javascript/regions.scm' },
  scss: { grammar: 'scss/grammar.wasm', colors: ['scss/deck.scm'] },
  typescript: {
    grammar: 'typescript/grammar.wasm', injections: 'javascript/injections.scm',
    colors: ['javascript/official.scm', 'typescript/official.scm', 'javascript/deck.scm', 'typescript/deck.scm'],
  },
  vue: { grammar: 'vue/grammar.wasm', colors: ['vue/deck.scm'], injections: 'vue/injections.scm' },
}

/** 嵌套时写的名字和登记的不一样的，比如 lang="ts" */
const ALIASES: Record<string, string> = {
  bash: 'shellscript', 'c#': 'csharp', 'c++': 'cpp', cjs: 'javascript', cs: 'csharp', dockerfile: 'docker', env: 'dotenv', golang: 'go', gql: 'graphql', gradle: 'groovy',
  htm: 'html', js: 'javascript', json5: 'json', jsonc: 'json', kt: 'kotlin', makefile: 'make', md: 'markdown', mjs: 'javascript', patch: 'diff', ps1: 'powershell',
  protobuf: 'proto', py: 'python', rb: 'ruby', rs: 'rust', sh: 'shellscript', shell: 'shellscript', svg: 'xml', ts: 'typescript', wxml: 'html', yml: 'yaml', zsh: 'shellscript',
}

/** 嵌套语言写的名字对应哪个语言包，没有就给空的 */
export function packName(written: string) {
  const name = written.trim().toLowerCase(), real = ALIASES[name] ?? name
  return Object.hasOwn(LANGUAGES, real) ? real : ''
}
