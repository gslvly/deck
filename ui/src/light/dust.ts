// 光点：东西没了，就化成一把光点散掉或飞去某个地方；图标变样时，散开再聚成下一个。
// 每个光点在哪只由时间算出来，画在一块临时的画布上，完了就扔
import type { Point } from './route.ts'

export interface Grain {
  from: Point
  to: Point
  /** 路上往哪边绕 */
  bow: Point
  /** 晚多久出发，占全程的几成 */
  wait: number
  size: number
}

/** 过了 t（0 到 1）在哪、多亮 */
export function whereabouts(g: Grain, t: number): Point & { light: number } {
  const own = Math.min(1, Math.max(0, (t - g.wait) / (1 - g.wait))), k = own * own * (3 - 2 * own), s = 1 - k
  const mid = { x: (g.from.x + g.to.x) / 2 + g.bow.x, y: (g.from.y + g.to.y) / 2 + g.bow.y }
  return {
    x: s * s * g.from.x + 2 * s * k * mid.x + k * k * g.to.x,
    y: s * s * g.from.y + 2 * s * k * mid.y + k * k * g.to.y,
    light: Math.min(1, t * 9) * (1 - own ** 3),
  }
}

const random = (spread: number) => (Math.random() - 0.5) * 2 * spread
const pick = <T>(list: T[], count: number): T[] => (list.length <= count ? list : Array.from({ length: count }, () => list[Math.floor(Math.random() * list.length)]!))

/** 一段字在屏幕上亮着的那些点 */
function inkOf(element: Element, most = 260): Point[] {
  const box = element.getBoundingClientRect(), left = Math.max(0, box.left), top = Math.max(0, box.top)
  const width = Math.min(innerWidth, box.right) - left, height = Math.min(innerHeight, box.bottom) - top
  if (width < 1 || height < 1) return []
  const canvas = new OffscreenCanvas(Math.ceil(width), Math.ceil(height)), c = canvas.getContext('2d', { willReadFrequently: true })!
  const texts = document.createTreeWalker(element, NodeFilter.SHOW_TEXT), range = document.createRange()
  let drawn = 0
  for (let node = texts.nextNode(); node && drawn < most; node = texts.nextNode()) {
    const { font, opacity } = getComputedStyle(node.parentElement!), words = node.textContent!
    if (opacity === '0') continue // 收着的字
    c.font = font
    c.textBaseline = 'middle'
    for (let i = 0; i < words.length && drawn < most; i++, drawn++) {
      range.setStart(node, i)
      range.setEnd(node, i + 1)
      const r = range.getBoundingClientRect()
      if (r.width) c.fillText(words[i]!, r.left - left, r.top - top + r.height / 2)
    }
  }
  const { data } = c.getImageData(0, 0, canvas.width, canvas.height), points: Point[] = []
  for (let i = 3; i < data.length; i += 4) if (data[i]! > 110) points.push({ x: left + ((i >> 2) % canvas.width), y: top + Math.floor((i >> 2) / canvas.width) })
  return points
}

/** 一个图标的笔画上，隔得一样远的点 */
function strokesOf(icon: SVGSVGElement, count: number): Point[] {
  const path = icon.querySelector('path')!, all = path.getTotalLength(), at = path.getScreenCTM()!
  return Array.from({ length: count }, (_, i) => { const p = path.getPointAtLength((all * i) / count).matrixTransform(at); return { x: p.x, y: p.y } })
}

function fly(grains: Grain[], color: string, ms: number) {
  if (!grains.length || document.hidden) return Promise.resolve()
  const xs = grains.flatMap((g) => [g.from.x, g.to.x, g.from.x + g.bow.x, g.to.x + g.bow.x]), ys = grains.flatMap((g) => [g.from.y, g.to.y, g.from.y + g.bow.y, g.to.y + g.bow.y])
  const x0 = Math.max(0, Math.min(...xs) - 6), y0 = Math.max(0, Math.min(...ys) - 6), w = Math.min(innerWidth, Math.max(...xs) + 6) - x0, h = Math.min(innerHeight, Math.max(...ys) + 6) - y0
  const canvas = document.createElement('canvas'), k = devicePixelRatio, c = canvas.getContext('2d')!
  canvas.className = 'dust'
  canvas.width = w * k
  canvas.height = h * k
  Object.assign(canvas.style, { left: `${x0}px`, top: `${y0}px`, width: `${w}px`, height: `${h}px` })
  document.body.append(canvas)
  const start = performance.now()
  return new Promise<void>((done) => {
    const end = () => { canvas.remove(); done() }
    const tick = (now: number) => {
      const t = (now - start) / ms
      if (t >= 1) return end()
      c.setTransform(k, 0, 0, k, -x0 * k, -y0 * k)
      c.clearRect(x0, y0, w, h)
      c.globalCompositeOperation = 'lighter'
      c.fillStyle = color
      for (const g of grains) {
        const p = whereabouts(g, Math.max(0, t))
        c.globalAlpha = p.light
        c.fillRect(p.x - g.size / 2, p.y - g.size / 2, g.size, g.size)
        c.globalAlpha = p.light * 0.13
        c.fillRect(p.x - g.size * 1.6, p.y - g.size * 1.6, g.size * 3.2, g.size * 3.2)
      }
      requestAnimationFrame(tick)
    }
    requestAnimationFrame(tick)
    setTimeout(end, ms + 400) // 窗口藏起来时不会再画，也要收掉
  })
}

export interface Scatter { color?: string; ms?: number; count?: number; /** 飞去哪；不给就原地往上飘散 */ to?: Point }

/** 元素里的字化成光点。元素接着就可以去掉 */
export function scatter(element: Element, { color = getComputedStyle(element).color, ms = 620, count = 220, to }: Scatter = {}) {
  const ink = inkOf(element), xs = ink.map((p) => p.x), left = Math.min(...xs), wide = Math.max(1, Math.max(...xs) - left)
  return fly(pick(ink, count).map((from): Grain => ({
    from, to: to ? { x: to.x + random(3), y: to.y + random(3) } : { x: from.x + 12 + random(26), y: from.y - 10 + random(16) },
    bow: to ? { x: random(30), y: random(26) } : { x: random(8), y: random(8) },
    wait: 0.42 * ((from.x - left) / wide) + Math.random() * 0.12, size: 0.9 + Math.random() * 0.9,
  })), color, ms)
}

/** 图标换成下一个样子：笔画散成光点，再聚成新的。change 里换图标 */
export function morph(icon: SVGSVGElement, change: () => void, { color = getComputedStyle(icon).color, ms = 380 } = {}) {
  const count = 70, from = strokesOf(icon, count)
  change()
  const to = strokesOf(icon, count)
  icon.animate([{ opacity: 0, offset: 0 }, { opacity: 0, offset: 0.55 }, { opacity: 1, offset: 1 }], { duration: ms, easing: 'ease-in' })
  return fly(from.map((p, i): Grain => ({ from: p, to: to[i]!, bow: { x: random(11), y: random(11) }, wait: Math.random() * 0.2, size: 1 + Math.random() * 0.6 })), color, ms)
}

/** 从一个地方崩开 */
export function burst(at: Point, { color, ms = 520, count = 34, reach = 22 }: { color: string; ms?: number; count?: number; reach?: number }) {
  return fly(Array.from({ length: count }, (_, i): Grain => {
    const a = (i / count) * 2 * Math.PI + random(0.2), r = reach * (0.45 + Math.random() * 0.55)
    return { from: at, to: { x: at.x + Math.cos(a) * r, y: at.y + Math.sin(a) * r }, bow: { x: random(3), y: random(3) }, wait: Math.random() * 0.1, size: 1 + Math.random() * 1.2 }
  }), color, ms)
}
