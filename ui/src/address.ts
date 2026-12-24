// 地址框里常会贴进来整串的：root@1.2.3.4:2222、ssh -p 2222 root@host、ssh://root@host。拆开填到各自的格子里
export interface Address { host: string; user?: string; port?: number }

export function parseAddress(text: string): Address {
  let user: string | undefined, port: number | undefined, host = ''
  const words = text.trim().replace(/^ssh:\/\//, '').replace(/\/+$/, '').split(/\s+/)
  if (words[0] === 'ssh') words.shift()
  for (let i = 0; i < words.length; i++) {
    const w = words[i]!, option = /^-([pl])(.*)$/.exec(w)
    if (option) {
      const value = option[2] || words[++i] || ''
      if (option[1] === 'p') port = number(value)
      else user = value || undefined
    } else if (!w.startsWith('-')) host ||= w
  }
  const at = host.lastIndexOf('@')
  if (at >= 0) { user = host.slice(0, at) || user; host = host.slice(at + 1) }
  // 冒号不止一个又没有方括号的是 IPv6，不是端口
  const tail = /^(\[[^\]]+\]|[^:]+):(\d+)$/.exec(host)
  if (tail) { host = tail[1]!; port = number(tail[2]!) }
  return { host: host.replace(/^\[|\]$/g, ''), ...(user && { user }), ...(port && { port }) }
}

const number = (s: string) => { const n = Number(s); return Number.isInteger(n) && n > 0 && n < 65536 ? n : undefined }
