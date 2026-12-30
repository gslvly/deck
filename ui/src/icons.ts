// 自己画的线条图标，16×16。按钮都用它：鼠标放上去，一个光点沿着笔画走一遍；要说清楚做什么的，字跟着展开
import { el } from './label.ts'

export const ICONS = {
  add: 'M8 3.2v9.6M3.2 8h9.6',
  close: 'M4.2 4.2l7.6 7.6M11.8 4.2l-7.6 7.6',
  minimize: 'M3.6 8h8.8',
  maximize: 'M5 3.6h6A1.4 1.4 0 0 1 12.4 5v6a1.4 1.4 0 0 1-1.4 1.4H5A1.4 1.4 0 0 1 3.6 11V5A1.4 1.4 0 0 1 5 3.6z',
  restore: 'M4 6.2h4.6a1.2 1.2 0 0 1 1.2 1.2V12a1.2 1.2 0 0 1-1.2 1.2H4A1.2 1.2 0 0 1 2.8 12V7.4A1.2 1.2 0 0 1 4 6.2zM6.4 3.7c.2-.5.7-.9 1.3-.9h4.1c.8 0 1.4.6 1.4 1.4v4.1c0 .6-.4 1.1-.9 1.3',
  folders: 'M2 11.4V4.7c0-.9.6-1.5 1.5-1.5h2.3c.4 0 .8.2 1 .5l.9 1.1h4.8c.9 0 1.5.6 1.5 1.5v5c0 .9-.6 1.5-1.5 1.5h-9c-.9 0-1.5-.6-1.5-1.4z',
  agents: 'M7 2.4c.5 3.6 2 5.1 5.6 5.6C9 8.5 7.5 10 7 13.6 6.5 10 5 8.5 1.4 8 5 7.5 6.5 6 7 2.4zM12.7 1.6c.2 1.3.8 1.9 2.1 2.1-1.3.2-1.9.8-2.1 2.1-.2-1.3-.8-1.9-2.1-2.1 1.3-.2 1.9-.8 2.1-2.1z',
  secretary: 'M4.4 3h7.2c.8 0 1.4.6 1.4 1.4v4.8c0 .8-.6 1.4-1.4 1.4H8l-2.9 2.6v-2.6h-.7c-.8 0-1.4-.6-1.4-1.4V4.4C3 3.6 3.6 3 4.4 3zM5.9 6.2v1.2M10.1 6.2v1.2',
  fresh: 'M12.6 7.6v3.6c0 .8-.6 1.4-1.4 1.4H4.8c-.8 0-1.4-.6-1.4-1.4V4.8c0-.8.6-1.4 1.4-1.4h3.6M11.4 2.4v4M9.4 4.4h4',
  terminal: 'M3 4.6 6.4 8 3 11.4M8.6 11.6H13',
  edit: 'M10.8 3a1.56 1.56 0 0 1 2.2 2.2L5.5 12.7l-2.9.7.7-2.9zM9.5 4.3l2.2 2.2',
  rename: 'M7 4.6H3.4A1.4 1.4 0 0 0 2 6v4a1.4 1.4 0 0 0 1.4 1.4H7M11.8 4.6h.8A1.4 1.4 0 0 1 14 6v4a1.4 1.4 0 0 1-1.4 1.4h-.8M9.4 2.8v10.4M7.9 2.8h3M7.9 13.2h3',
  source: 'M5.4 4.4 1.9 8l3.5 3.6M10.6 4.4 14.1 8l-3.5 3.6',
  render: 'M1.6 8S3.9 3.8 8 3.8 14.4 8 14.4 8 12.1 12.2 8 12.2 1.6 8 1.6 8zM8 9.9a1.9 1.9 0 1 0 0-3.8 1.9 1.9 0 0 0 0 3.8z',
  format: 'M2.4 3.8h7.2M2.4 8h4.4M2.4 12.2h7.2M11.8 5c.3 2.1 1 2.7 3 3-2 .3-2.7.9-3 3-.3-2.1-1-2.7-3-3 2-.3 2.7-.9 3-3z',
  check: 'M3 8.6l3.3 3.2L13 4.6',
  deny: 'M8 13.4A5.4 5.4 0 1 0 8 2.6a5.4 5.4 0 0 0 0 10.8zM4.3 4.3l7.4 7.4',
  reply: 'M6.4 3.8 2.4 7.8l4 4M2.4 7.8h6.9a4.3 4.3 0 0 1 4.3 4.3v.5',
  open: 'M6.2 3.6h6.2v6.2M12.4 3.6 3.8 12.2',
  copy: 'M6.6 5.4h5.2A1.2 1.2 0 0 1 13 6.6v5.6a1.2 1.2 0 0 1-1.2 1.2H6.6a1.2 1.2 0 0 1-1.2-1.2V6.6a1.2 1.2 0 0 1 1.2-1.2zM3.2 10.4c-.5-.2-.8-.6-.8-1.2V4a1.4 1.4 0 0 1 1.4-1.4H9c.6 0 1 .3 1.2.8',
  path: 'M6.6 9.4a2.7 2.7 0 0 0 3.9 0l2.2-2.2a2.75 2.75 0 0 0-3.9-3.9l-.9.9M9.4 6.6a2.7 2.7 0 0 0-3.9 0L3.3 8.8a2.75 2.75 0 0 0 3.9 3.9l.9-.9',
  paste: 'M5.6 3.4H4.4a1.2 1.2 0 0 0-1.2 1.2v7.6a1.2 1.2 0 0 0 1.2 1.2h7.2a1.2 1.2 0 0 0 1.2-1.2V4.6a1.2 1.2 0 0 0-1.2-1.2h-1.2M6.4 2.4h3.2a.8.8 0 0 1 .8.8v.6a.8.8 0 0 1-.8.8H6.4a.8.8 0 0 1-.8-.8v-.6a.8.8 0 0 1 .8-.8z',
  newFile: 'M9 2.4H4.9a1.3 1.3 0 0 0-1.3 1.3v8.6a1.3 1.3 0 0 0 1.3 1.3h6.2a1.3 1.3 0 0 0 1.3-1.3V5.8zM9 2.4v3.4h3.4M8 8v3.6M6.2 9.8h3.6',
  newFolder: 'M2 11.4V4.7c0-.9.6-1.5 1.5-1.5h2.3c.4 0 .8.2 1 .5l.9 1.1h4.8c.9 0 1.5.6 1.5 1.5v5c0 .9-.6 1.5-1.5 1.5h-9c-.9 0-1.5-.6-1.5-1.4zM8 7.2v3.4M6.3 8.9h3.4',
  workspace: 'M8 2.4 14 5.6 8 8.8 2 5.6zM2.4 8.7 8 11.7l5.6-3',
  reveal: 'M6.4 3.4H4.2a1.4 1.4 0 0 0-1.4 1.4v7a1.4 1.4 0 0 0 1.4 1.4h7a1.4 1.4 0 0 0 1.4-1.4V9.6M9.4 2.8h3.8v3.8M13.2 2.8 7.6 8.4',
  computer: 'M3.6 4.8c0-.7.5-1.2 1.2-1.2h6.4c.7 0 1.2.5 1.2 1.2v5.4H3.6zM1.8 12.6h12.4',
  server: 'M3 4.2c0-.7.5-1.2 1.2-1.2h7.6c.7 0 1.2.5 1.2 1.2v2.1c0 .7-.5 1.2-1.2 1.2H4.2C3.5 7.5 3 7 3 6.3zM3 9.7c0-.7.5-1.2 1.2-1.2h7.6c.7 0 1.2.5 1.2 1.2v2.1c0 .7-.5 1.2-1.2 1.2H4.2c-.7 0-1.2-.5-1.2-1.2zM5.3 5.2h.01M5.3 10.8h.01',
  key: 'M8 8l5-5M11.2 4.8l1.7 1.7M5.6 13.2a2.8 2.8 0 1 0 0-5.6 2.8 2.8 0 0 0 0 5.6z',
  swap: 'M5 6.2 8 3.2l3 3M5 9.8l3 3 3-3',
  retry: 'M12.9 8.6A5 5 0 1 1 11.7 4.6L13 5.9M13 2.8v3.1H9.9',
  power: 'M5 4.2a5.2 5.2 0 1 0 6 0M8 2.4v5.2',
  trash: 'M2.8 4.4h10.4M6.2 4.2v-.8c0-.5.4-.9.9-.9h1.8c.5 0 .9.4.9.9v.8M4.2 4.6l.5 7.5c0 .7.6 1.3 1.3 1.3h4c.7 0 1.3-.6 1.3-1.3l.5-7.5M6.9 7.2v3.6M9.1 7.2v3.6',
} as const
export type IconName = keyof typeof ICONS

const SVG = 'http://www.w3.org/2000/svg'
export function svg(className: string, ...paths: [d: string, className?: string][]) {
  const s = document.createElementNS(SVG, 'svg')
  s.setAttribute('viewBox', '0 0 16 16')
  s.setAttribute('class', className)
  s.ariaHidden = 'true'
  for (const [d, name] of paths) {
    const p = document.createElementNS(SVG, 'path')
    p.setAttribute('d', d)
    if (name) p.setAttribute('class', name)
    s.append(p)
  }
  return s
}

/** 图标本身，加一层平时看不见的光点 */
export function icon(name: IconName) {
  const s = svg('icon', [ICONS[name]], [ICONS[name], 'glint'])
  s.lastElementChild!.setAttribute('pathLength', '1')
  return s
}
export const setIcon = (s: Element, name: IconName) => { for (const p of s.children) p.setAttribute('d', ICONS[name]) }

/** 只有图标的按钮。say 是鼠标放上去要展开出来的字，不给就只在提示里说 */
export function iconButton(name: IconName, label: string, { say = false, keys = '', className = '' } = {}) {
  const b = el('button', `glyph ${className}`.trim())
  b.append(icon(name), ...(say ? [el('span', 'say', label)] : []))
  b.title = keys ? `${label}（${keys}）` : label
  b.ariaLabel = label
  return b
}
