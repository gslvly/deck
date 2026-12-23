// 目录树里的图标：文件按类型给一个带颜色的小记号，不画纸张外框；文件夹自己开合，不用另外的箭头
import { svg } from './icons.ts'

const NS = 'http://www.w3.org/2000/svg'
const BLUE = '#74aeff', CYAN = '#5fd0e8', GREEN = '#69d394', YELLOW = '#e6c36c', ORANGE = '#eb9a6c', RED = '#f0827c', PINK = '#dd8fd0', VIOLET = '#b199f7', GREY = '#8b95a4'

/** 语言写两个字母，别的画记号 */
const MARKS = {
  braces: 'M6 3c-1.5 0-2 .7-2 2v1.4C4 7.4 3.5 8 2.5 8 3.5 8 4 8.6 4 9.6V11c0 1.3.5 2 2 2M10 3c1.5 0 2 .7 2 2v1.4c0 1 .5 1.6 1.5 1.6-1 0-1.5.6-1.5 1.6V11c0 1.3-.5 2-2 2',
  tag: 'M4.8 4.8 1.8 8l3 3.2M11.2 4.8l3 3.2-3 3.2M9 3.8 7 12.2',
  hash: 'M6.3 3 5 13M11 3 9.7 13M3 6.2h10.5M2.5 9.8H13',
  lines: 'M3 4.5h10M3 8h10M3 11.5h6',
  heading: 'M2.5 11.5v-7l3.2 3.8 3.2-3.8v7M12.3 4.5v6.6M10.4 9.4l1.9 1.9 1.9-1.9',
  picture: 'M4 3.2h8A1.3 1.3 0 0 1 13.3 4.5v7a1.3 1.3 0 0 1-1.3 1.3H4a1.3 1.3 0 0 1-1.3-1.3v-7A1.3 1.3 0 0 1 4 3.2zM3 11l3-3 2.3 2.3L10 8.8l3 2.7M10.3 6.1h.01',
  prompt: 'M3 4.6 6.4 8 3 11.4M8.6 11.6H13',
  lock: 'M4.6 7.2h6.8a.9.9 0 0 1 .9.9v3.8a.9.9 0 0 1-.9.9H4.6a.9.9 0 0 1-.9-.9V8.1a.9.9 0 0 1 .9-.9zM5.5 7V5.4a2.5 2.5 0 0 1 5 0V7',
  box: 'M8 2.5 13 5.2v5.6L8 13.5 3 10.8V5.2zM3.2 5.4 8 8l4.8-2.6M8 8v5.3',
  branch: 'M5 4.9v6.2M5 4.9a1.3 1.3 0 1 0 0-2.6 1.3 1.3 0 0 0 0 2.6zM5 13.7a1.3 1.3 0 1 0 0-2.6 1.3 1.3 0 0 0 0 2.6zM11.3 7.3a1.3 1.3 0 1 0 0-2.6 1.3 1.3 0 0 0 0 2.6zM11.3 7.3c0 2-2.3 2.7-5.9 3.3',
  dials: 'M2.8 5h5.4M11.6 5h1.6M2.8 11h1.6M7.8 11h5.4M9.9 6.7a1.7 1.7 0 1 0 0-3.4 1.7 1.7 0 0 0 0 3.4zM6.1 12.7a1.7 1.7 0 1 0 0-3.4 1.7 1.7 0 0 0 0 3.4z',
  table: 'M8 6.6c2.9 0 5-.9 5-2s-2.1-2-5-2-5 .9-5 2 2.1 2 5 2zM3 4.6v6.8c0 1.1 2.1 2 5 2s5-.9 5-2V4.6M3 8c0 1.1 2.1 2 5 2s5-.9 5-2',
  page: 'M9 2.4H4.9a1.3 1.3 0 0 0-1.3 1.3v8.6a1.3 1.3 0 0 0 1.3 1.3h6.2a1.3 1.3 0 0 0 1.3-1.3V5.8zM9 2.4v3.4h3.4',
}
type Mark = keyof typeof MARKS

const KINDS: [exts: string, look: string, color: string][] = [
  ['ts tsx mts cts', 'TS', BLUE], ['js jsx mjs cjs', 'JS', YELLOW], ['go', 'GO', CYAN], ['py pyi', 'PY', BLUE], ['rs', 'RS', ORANGE], ['java', 'JV', ORANGE], ['kt kts', 'KT', VIOLET],
  ['c h', 'C', BLUE], ['cc cpp cxx hpp', 'C+', BLUE], ['cs', 'C#', GREEN], ['rb', 'RB', RED], ['php', 'PH', VIOLET], ['swift', 'SW', ORANGE], ['lua', 'LU', BLUE], ['dart', 'DT', CYAN],
  ['json jsonc json5', 'braces', YELLOW], ['yaml yml toml ini conf cfg env properties editorconfig', 'dials', GREY],
  ['vue svelte', 'tag', GREEN], ['html htm xml', 'tag', ORANGE], ['css scss sass less', 'hash', VIOLET], ['vert frag glsl wgsl', 'hash', CYAN],
  ['md mdx markdown', 'heading', BLUE], ['txt log csv', 'lines', GREY], ['png jpg jpeg gif webp avif bmp ico svg', 'picture', PINK],
  ['sh bash zsh fish ps1 bat cmd', 'prompt', GREEN], ['zip gz tar tgz xz 7z rar jar wasm exe dll so syso', 'box', GREY], ['sql db sqlite', 'table', ORANGE], ['lock sum', 'lock', GREY], ['mod work', 'box', CYAN],
]
const BY_EXT = new Map(KINDS.flatMap(([exts, look, color]) => exts.split(' ').map((e) => [e, [look, color]] as const)))
const BY_NAME = new Map<string, readonly [string, string]>([
  ['dockerfile', ['box', BLUE]], ['makefile', ['prompt', ORANGE]], ['license', ['lines', YELLOW]], ['package-lock.json', ['lock', GREY]], ['pnpm-lock.yaml', ['lock', GREY]],
  ['.gitignore', ['branch', ORANGE]], ['.gitattributes', ['branch', ORANGE]], ['.gitmodules', ['branch', ORANGE]], ['.env', ['dials', YELLOW]],
])

/** 这个文件用什么记号、什么颜色 */
export function lookOf(name: string): readonly [look: string, color: string] {
  const low = name.toLowerCase(), dot = low.lastIndexOf('.')
  return BY_NAME.get(low) ?? (dot < 0 ? undefined : BY_EXT.get(low.slice(dot + 1))) ?? ['page', GREY]
}

export function fileIcon(name: string) {
  const [look, color] = lookOf(name)
  const s = look in MARKS ? svg('icon kind', [MARKS[look as Mark]]) : letters(look)
  s.style.color = color
  return s
}

function letters(text: string) {
  const s = svg('icon kind letters'), t = document.createElementNS(NS, 'text')
  t.setAttribute('x', '8')
  t.setAttribute('y', '11.2')
  t.textContent = text
  s.append(t)
  return s
}

/** 文件夹前面那一片，合着和翻开的样子。和 sidebar.css 里的一样 */
export const FOLDER = {
  shut: 'M3.8 12.8C3 12.8 2.4 12.2 2.4 11.4L2.4 7.7C2.4 7.2 2.7 6.9 3.2 6.9L12.9 6.9C13.4 6.9 13.7 7.2 13.7 7.7L13.7 11.4C13.7 12.2 13.1 12.8 12.3 12.8Z',
  open: 'M3.5 12.8C2.7 12.8 2.2 12.1 2.5 11.4L4 8.1C4.2 7.7 4.6 7.4 5.1 7.4L14.3 7.4C14.9 7.4 15.3 8 15.1 8.6L13.9 11.8C13.7 12.4 13.1 12.8 12.5 12.8Z',
}

/** 文件夹：后面一片不动，前面一片在展开时翻下来，由 sidebar.css 变形。macOS 的 WebKit 不认 CSS 里的 d，改成两片换着显示 */
export const folderIcon = () => svg('icon folder', ['M2.4 12V4.7c0-.9.6-1.5 1.5-1.5h2c.4 0 .8.2 1 .5l.8 1.1h4.5c.9 0 1.5.6 1.5 1.5v.7'], [FOLDER.shut, 'front'], [FOLDER.open, 'front ajar'])
