// 每台机器长什么样：一种光色，加一种光丝绕出来的图形。只管算，不管画。
// 用法：setLook(元素, 编号)，它里面的 --m、--m2（这台的两种颜色）和 --cool（在忙、你在哪）就都是这台的。颜色在 machine.css，和这里一致
import type { Rgb } from '../light/picture.ts'

export interface Hue { name: string; tint: Rgb; shade: Rgb }
const rgb = (hex: number): Rgb => [(hex >> 16) / 255, ((hex >> 8) & 255) / 255, (hex & 255) / 255]
/** 避开暖光、绿、红：那几种说的是会话的状态，不是哪台机器 */
export const HUES: Hue[] = [
  { name: '晴蓝', tint: rgb(0x5ca8ff), shade: rgb(0x996bff) },
  { name: '蔷薇', tint: rgb(0xff7ab8), shade: rgb(0xb45cff) },
  { name: '青碧', tint: rgb(0x3fe0dc), shade: rgb(0x2f7dff) },
  { name: '月白', tint: rgb(0xe8eefa), shade: rgb(0x7f93c2) },
  { name: '藤紫', tint: rgb(0xa98bff), shade: rgb(0x5b4dff) },
  { name: '新柳', tint: rgb(0xcdea62), shade: rgb(0x2fc4a4) },
]
export const FIGURES = ['环', '花', '潮', '结', '螺', '月'] as const

/** 本机固定用 0。6 和它同色，不给服务器用 */
export const HERE = 0
export const CHOICES = [1, 2, 3, 4, 5, 7, 8, 9, 10, 11]
export const hueOf = (look: number) => HUES[look % HUES.length]!
/** 前六个颜色和图形一一对应，后六个同样的颜色换一种图形 */
export const figureOf = (look: number) => (look + (look >= 6 ? 2 : 0)) % FIGURES.length
export const lookName = (look: number) => `${hueOf(look).name} · ${FIGURES[figureOf(look)]}`

export function setLook(e: HTMLElement, look: number) {
  const value = String(look % 12)
  if (e.dataset.look !== value) e.dataset.look = value
}

export const mix = (a: Rgb, b: Rgb, k: number): Rgb => [a[0] + (b[0] - a[0]) * k, a[1] + (b[1] - a[1]) * k, a[2] + (b[2] - a[2]) * k]
/** 本机的三种冷色 */
const COOL: [Rgb, Rgb][] = [[[0.36, 0.66, 1], [0.6, 0.42, 1]], [[0.25, 0.82, 0.95], [0.28, 0.45, 1]], [[0.56, 0.5, 1], [0.88, 0.45, 0.95]]]
/** 同一台上的几个会话深浅不同，分得开，又看得出是一家的。和 machine.css 里的 --aqua、--violet 对着 */
export function shades(look: number): [Rgb, Rgb][] {
  if (look === HERE) return COOL
  const { tint, shade } = hueOf(look)
  return [[tint, shade], [mix(tint, [1, 1, 1], 0.3), tint], [mix(tint, shade, 0.5), shade]]
}

export interface Dot { x: number; y: number }
const TAU = 2 * Math.PI
/** 一种图形有几根丝 */
export const THREADS = [3, 2, 3, 2, 2, 3]

/** 第 n 根丝上走到 t（0 到 1）的那一点，在半径 1 的圆里。p 是流到哪了，走满一圈接得上；live 是动得多厉害，0 是静的 */
export function trace(figure: number, n: number, t: number, p: number, live: number): Dot {
  const a = t * TAU
  switch (figure) {
    case 0: { // 环：几根丝拧成一圈
      const r = 0.8 + (0.05 + 0.08 * live) * Math.sin(2 * a + p + n * TAU / 3)
      return { x: r * Math.sin(a), y: -r * Math.cos(a) }
    }
    case 1: { // 花：五瓣，两层错开，慢慢转
      const r = (n ? 0.4 : 0.68) + (n ? 0.17 : 0.27) * Math.cos(5 * a + n * Math.PI), b = a + p / 5
      return { x: r * Math.sin(b), y: -r * Math.cos(b) }
    }
    case 2: { // 潮：三道浪一起往前推
      const x = 2 * t - 1, hold = Math.sqrt(Math.max(0, 1 - x * x))
      return { x: 0.98 * x, y: (n - 1) * 0.5 * hold + 0.26 * hold * Math.sin(1.6 * Math.PI * x - p + n * 0.75) }
    }
    case 3: { // 结：一根丝打成三叶结，边上贴着一根细的，慢慢转
      const b = -p / 5, x = (Math.sin(a) + 2 * Math.sin(2 * a)) / 3.05, y = (Math.cos(a) - 2 * Math.cos(2 * a)) / 3.05, k = n ? 0.8 - 0.06 * live * Math.sin(p) : 1
      return { x: k * (x * Math.cos(b) - y * Math.sin(b)), y: k * (x * Math.sin(b) + y * Math.cos(b)) }
    }
    case 4: { // 螺：两条臂从中间往外转
      const r = 0.1 + 0.84 * t, b = 1.35 * TAU * t + p + n * Math.PI
      return { x: r * Math.cos(b), y: r * Math.sin(b) }
    }
    default: { // 月：三个圈在一处相切，晃着
      const r = [0.88, 0.62, 0.36][n]!, lean = -Math.PI / 4 + 0.55 * live * Math.sin(p + n * 0.5), off = 0.88 - r
      return { x: off * Math.sin(lean) + r * Math.sin(a + lean), y: off * Math.cos(lean) + r * Math.cos(a + lean) }
    }
  }
}

/** 从徽记里抽出来、从名字底下过去的那两根丝，离中线多高。x 是走了多少像素；每种图形的走法不一样 */
export function drift(figure: number, n: number, x: number, p: number): number {
  const s = n ? -1 : 1
  switch (figure) {
    case 0: return s * 3 * Math.sin(x / 17 - p) // 拧着走
    case 1: return s * 4.2 * Math.sin(x / 15) * Math.cos(x / 60 - p) // 一瓣一瓣
    case 2: return 3.8 * Math.sin(x / 24 - p + n * 0.9) // 一前一后两道浪
    case 3: return s * 4 * Math.sin(x / 9 - p) * (0.45 + 0.55 * Math.cos(x / 41 - p)) // 打着结
    case 4: return s * 4.4 * Math.sin(x / 6 - p * 2) * Math.exp(-(((x + 40 - ((p / TAU) % 1) * 330) / 34) ** 2)) // 一团拧紧的往前跑
    default: return 2.4 - 5.8 * Math.abs(Math.sin(x / 34 - p / 2 + n * 0.6)) // 一弯一弯
  }
}
