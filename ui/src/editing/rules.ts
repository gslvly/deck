// 每种语言打字时要知道的：注释符号、引号、什么时候缩进。按 syntax.ts 里的语言名查；加语言只加一条
export interface Rules {
  /** 行注释、块注释的符号 */
  line?: string
  block?: [open: string, close: string]
  /** 打一个补一对的，默认是括号和两种引号 */
  pairs?: string[]
  /** 能写三个引号的 */
  triple?: string[]
  /** 字符串前面能带的字母 */
  prefixes?: string[]
  /** 哪些引号里是字符串，找括号时跳过。默认是 pairs 里的引号 */
  strings?: string
  /** 哪些引号里反斜杠不算转义 */
  raw?: string
  /** 有正则，里面的括号不算 */
  regex?: boolean
  /** 也算在一个词里的符号 */
  word?: string
  /** 这样的行，下一行多一层（开括号不用写，都算） */
  opens?: RegExp
  /** 开头是这样的行，比上面退一层 */
  closes?: RegExp
  /** 退的时候对齐外面最近的哪种行，没有这种行就不动。不写就是退一层 */
  peers?: RegExp
  /** 结尾是这样，这句还没写完，下一行多一层，写完再退回来 */
  more?: RegExp
  /** 开头是这样，是接着上一行写的 */
  starts?: RegExp
  /** 一句的结尾有分号，没写就还没完 */
  semi?: boolean
  /** 这样的行结尾是逗号，也是没写完；别的逗号只是隔开几项 */
  comma?: RegExp
  /** 写完这样的行，下一行退一层，比如 shell 的 ;; */
  leaves?: RegExp
  /** public: 这样的行，下一行比外面那个括号多一层 */
  inner?: RegExp
  /** 这样的行不看，再往上找，比如 C 的 #endif */
  skips?: RegExp
  /** case 这样的标签：比外面那个括号多几层 */
  labels?: 0 | 1
  /** 不带大括号的 if、for：下一行多一层，再下一行退回来 */
  single?: boolean
  /** 打到这样时重新算这一行的缩进 */
  typed?: RegExp
  /** 不是代码，回车就照抄上一行的缩进 */
  plain?: boolean
  /** 缩进看标签，不看括号；打 > 和 </ 时补上结束标签 */
  markup?: boolean
  /** 代码里夹着标签，只补结束标签 */
  jsx?: boolean
}

const slashes: Rules = { line: '//', block: ['/*', '*/'] }
const angles: Rules = { block: ['<!--', '-->'] }
const hash: Rules = { line: '#' }

const BRACKETS = ['(', '[', '{'], QUOTES = [...BRACKETS, "'", '"'], WITH_BACKTICK = [...QUOTES, '`']
const LABEL = /^(case\b.*|default\s*):$/
// 没写完的一句：= 和运算符结尾。x++、i--、import a.*、String? 不是
const MORE = /(?:=|=>|->|(?<!\+)\+|(?<!-)-|(?<!\.|\bimport\s+)\*|[/%&|^]|\s\?\??|\s[<>]|<<|>>>?|[\w)\]?!\s]\.|\s:|\?.*:|\b(?:instanceof|extends|implements|throws))$/
const STARTS = /^(?:\.{1,2}(?=[\w$\s]|$)|\?\.|\?->|->|\?\?|&&|\|\||<<|[?:|]:?(?=\s|$)|[-+*/%&^](?=\s)|(?:extends|implements|throws|where)\b(?!\s*[:=(.,;]))/
/** 接着写的一句，有分号的和没有的 */
const flow: Rules = { more: MORE, starts: STARTS }, semi: Rules = { ...flow, semi: true }
/** C 的返回类型单独一行：static int * */
const POINTER = '(?!return\\b)\\w[\\w\\s]*\\s\\*+$'
const DECLARATION = /^[\w<>:.]+[\s*&]+\w+\s*(?:=.*)?,$/
const CASE = /^\s*(?:case |default:|\{|\})$/, CASE_LINE = /^\s*(?:case .*?:|default:|\{\}?|\})$/

const c: Rules = { ...slashes, ...semi, more: new RegExp(`^(?!${POINTER}).*${MORE.source}|\\\\$`), comma: DECLARATION, skips: /^\s*#.*(?<!\\)$/, prefixes: ['L', 'u', 'U', 'u8', 'LR', 'UR', 'uR', 'u8R', 'R'], opens: LABEL, labels: 1, single: true, typed: CASE }
const js: Rules = { ...slashes, ...flow, more: new RegExp(`${MORE.source}|\\b(?:typeof|new|in|of|as|await|throw)$|^(?:[\\w$]+|_+)\\??:$`), comma: /^(?:export\s+)?(?:const|let|var)\b/, pairs: WITH_BACKTICK, regex: true, word: '$', opens: LABEL, labels: 1, single: true, typed: /^\s*(?:case |default:|\{|\}|<\/)$/ }
const jsx: Rules = { ...js, jsx: true }
const css: Rules = { block: slashes.block!, semi: true, more: /^(?:--|[$@])?[\w-]+:(?:\s.*[+*/-])?$/, comma: /^(?:--|[$@])?[\w-]+:\s/, word: '-', typed: /^\s*\}$/ }

const RULES: Record<string, Rules> = {
  bat: { line: '@REM', more: /\^$/, strings: '"', raw: '"' },
  c,
  cpp: { ...c, inner: /^(?:public|private|protected)\s*:$/ },
  csharp: { ...slashes, ...semi, comma: DECLARATION, opens: LABEL, labels: 1, single: true, typed: CASE_LINE },
  css,
  dart: { ...slashes, ...semi, opens: LABEL, labels: 1, single: true, typed: CASE_LINE },
  diff: { ...hash, plain: true },
  docker: { ...hash, more: /\\$/ },
  dotenv: hash,
  go: { ...slashes, ...flow, comma: /^case\b/, pairs: WITH_BACKTICK, raw: '`', opens: LABEL, labels: 0, typed: /^\s*(?:case\b|default\b|\})$/ },
  graphql: { ...hash, ...flow, triple: ['"'] },
  groovy: { ...slashes, ...flow, triple: ["'", '"'], opens: LABEL, labels: 1, single: true, typed: CASE },
  html: { ...angles, word: '-_', markup: true, typed: /^\s*<\/\w+\W$/ },
  ini: hash,
  java: { ...slashes, ...semi, comma: DECLARATION, opens: LABEL, labels: 1, single: true, typed: CASE },
  javascript: jsx,
  json: { ...slashes, more: /:$/, pairs: ['[', '{', '"'], typed: /^\s*[}\]]$/ },
  /** 标签中间的字，不是一种语言，语言包的 regions 规则里会写到 */
  'jsx-text': { ...jsx, more: undefined, starts: undefined, comma: undefined, line: undefined, block: ['{/*', '*/}'] },
  jsx,
  kotlin: { ...slashes, ...flow, single: true, triple: ['"'], typed: CASE_LINE },
  less: { ...css, line: '//', word: '@-' },
  lua: {
    line: '--', block: ['--[[', ']]--'], more: /(?:[=+*/%^&|<>~-]|\.\.|\b(?:and|or|not))$/, starts: /^(?:and\b|or\b|\.\.|[.:]\w)/, opens: /\b(then|do|repeat|else)$|\bfunction\b[^()]*\([^()]*\)$/, closes: /^(end|else|elseif|until)\b/,
    typed: /^\s*(?:end|until|else|\)|\})$/,
  },
  make: { ...hash, strings: '', more: /\\$/, opens: /^[^\s#:=][^:=]*::?(?!=)([^=]*)$/ },
  markdown: { ...angles, strings: '' },
  nginx: { ...hash, typed: /^\s*\}$/ },
  php: {
    ...slashes, ...semi, prefixes: ['b', 'B'], word: '$', labels: 1, single: true,
    opens: /^(?:case\b.*|default\s*|(?:if|elseif|else|for|foreach|while|switch)\b.*):$/,
    closes: /^(?:end(?:if|for|foreach|switch|while)|else(?:if)?)\b/, peers: /^(?:if|elseif|else|for|foreach|while|switch)\b.*:$/,
    typed: /^\s*(?:case |default:|end(?:if|for(?:each)?|switch|while)|else(?:if)?|\{|\})$/,
  },
  powershell: { line: '#', more: /(?:[|`=*/%]|\s\+|\s-|\s-(?:and|or|eq|ne|match|like|join|split|replace|f))$/, block: ['<#', '#>'], raw: '\'"', comma: /./, typed: /^\s*\}$/ },
  properties: { ...hash, more: /\\$/, strings: '' },
  proto: { ...slashes, ...semi, typed: /^\s*\}$/ },
  python: {
    ...hash, triple: ["'", '"'], prefixes: ['f', 'fr', 'rf', 'r', 'u', 'b', 'br', 'rb', 'F', 'FR', 'RF', 'R', 'U', 'B', 'BR', 'RB'],
    opens: /:$/, closes: /^(else|elif|except|finally|case)\b/, peers: /^(?:if|elif|for|while|try|except|case)\b.*:$/,
    more: /(?:\\|[^=!<>]=|[-+/%&|^]|(?<!import\s+)\*|\b(?:and|or|not|in|is))$/, typed: /^\s*(?:[}\])]|else:|elif |except |except:|finally:|case )$/,
  },
  ruby: {
    ...hash, more: /(?:[=+*/%&|\\]|\s[-?:<>]|[\w)\]]\.|\b(?:and|or|not))$/, comma: /./, starts: /^(?:&?\.\w|&?\.$|&&|\|\|)/, opens: /^(def|class|module|if|unless|while|until|for|case|begin|else|elsif|when|rescue|ensure)\b(?!.*\bend\b)|(?:\bdo|\{)\s*\|[^|]*\|$|\bdo$|=\s*(if|unless|case|begin)\b(?!.*\bend\b)/,
    closes: /^(end|else|elsif|when|rescue|ensure)\b/, typed: /^\s*(?:end|rescue|elsif|else|when|\})$/,
  },
  rust: { ...slashes, ...semi, strings: '"', prefixes: ['b', 'r', 'br'], typed: /^\s*(?:\{|\})$/ },
  scss: { ...css, line: '//', word: '$-' },
  shellscript: {
    ...hash, pairs: WITH_BACKTICK, raw: "'", more: /(?:\\|&&|\|)$/, opens: /\b(?:then|do|else|in)$|^[^()\s=][^()=]*\)$|^\([^()\s;&]+(?:\s*\|\s*[^()\s;&]+)*\)$/, leaves: /^(?!\(?[^()]+\)).*;;$/,
    closes: /^(fi|done|esac|else|elif)\b/, typed: /^\s*(?:fi|done|esac|else|elif |\})$/,
  },
  sql: { line: '--', more: /(?:[=<>+/]|\|\||\b(?:and|or|not|in|as|on|by))$|^(?:select(?:\s+distinct)?|from|where|set|values|having|returning)$/i, comma: /./, block: slashes.block!, pairs: WITH_BACKTICK, raw: '\'"`' },
  swift: { ...slashes, ...flow, comma: /^(?:if|guard|while|let|var)\b/, pairs: WITH_BACKTICK, strings: '"', more: new RegExp(`${MORE.source}|\\bin$`), opens: LABEL, labels: 1, typed: /^\s*(?:case |default:|[)}\]])$/ },
  toml: { ...hash, raw: "'" },
  tsx: jsx,
  typescript: js,
  vue: { ...angles, pairs: ['{', '"'], word: '-_', markup: true, typed: /^\s*<\/\w+\W$/ },
  xml: { ...angles, markup: true, typed: /^\s*<\/[\w.:-]*>?$/ },
  yaml: { ...hash, raw: "'", opens: /:$|:\s+(?:[|>][-+\d]*|[&!]\S+)$|^-$/, typed: /^\s*[\]}]$/ },
}

export interface FullRules extends Rules { pairs: string[]; triple: string[]; prefixes: string[]; strings: string; raw: string }

const full = new Map(Object.entries(RULES).map(([name, r]): [string, FullRules] => {
  const pairs = r.pairs ?? QUOTES, strings = r.strings ?? (r.markup ? '' : pairs.filter((p) => !BRACKETS.includes(p)).join(''))
  // 接着写的点、问号，打出来就挪到该在的地方
  const typed = r.starts && new RegExp([r.typed?.source, name === 'ruby' ? '^\\s*&?\\.$' : '^\\s*(?:[.?:|]|&&|<<|->|(?:extends|implements|throws|where) )$'].filter(Boolean).join('|'))
  return [name, { ...r, typed: typed ?? r.typed, pairs, strings, triple: r.triple ?? [], prefixes: r.prefixes ?? [], raw: r.raw ?? '' }]
}))

/** 没有的给 undefined */
export const rulesOf = (language: string) => full.get(language)
