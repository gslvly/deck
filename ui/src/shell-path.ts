// 拖进终端的路径写成什么样：相对于终端所在的目录，有特殊字符就加引号，shell 和智能体都认得

/** 从 cwd 到 path 的相对路径。除了根目录没有共同的上级时，相对的又长又难认，用完整路径 */
export function relative(cwd: string, path: string): string {
  const from = cwd.split('/').filter(Boolean), to = path.split('/').filter(Boolean)
  let same = 0
  while (same < from.length && same < to.length && from[same] === to[same]) same++
  if (!same && from.length) return path
  return [...from.slice(same).map(() => '..'), ...to.slice(same)].join('/') || '.'
}

/** 按 UTF-8 的字节写。不用 \\u：macOS 自带的 bash 3.2 不认 */
const escapeBytes = (c: string) => [...new TextEncoder().encode(c)].map((b) => `\\x${b.toString(16).padStart(2, '0')}`).join('')

export function quote(path: string): string {
  const p = path.startsWith('-') ? `./${path}` : path // 不然会被当成选项
  if (/^[\p{L}\p{N}_@+:,./-]+$/u.test(p)) return p
  // 文件名里的换行、ESC 不能原样进终端，会被当成按键
  if (/[\x00-\x1f\x7f-\x9f]/.test(p)) {
    return `$'${p.replace(/['\\]/g, '\\$&').replace(/[\x00-\x1f\x7f-\x9f]/g, escapeBytes)}'`
  }
  return `'${p.replaceAll("'", `'\\''`)}'`
}
