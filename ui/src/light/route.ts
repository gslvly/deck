// 目录树里那根光丝走的路：从工作台的图标底下出发，沿着每一级的竖线往下，拐到指着的那一行。只管算
export interface Point { x: number; y: number }

/** 离图标中心多远开始、停下 */
const CLEAR = 11
const cubic = (a: Point, b: Point, c: Point, d: Point, t: number): Point => {
  const s = 1 - t, at = (k: 'x' | 'y') => s * s * s * a[k] + 3 * s * s * t * b[k] + 3 * s * t * t * c[k] + t * t * t * d[k]
  return { x: at('x'), y: at('y') }
}

/** icons 是从工作台到那一行，每一级图标的中心。返回 count 个点，沿路隔得一样远 */
export function route(icons: Point[], count: number): Point[] {
  const path: Point[] = [{ x: icons[0]!.x, y: icons[0]!.y + CLEAR }]
  const bend = (...p: [Point, Point, Point, Point]) => { for (let i = 1; i <= 14; i++) path.push(cubic(...p, i / 14)) }
  for (let k = 1; k < icons.length; k++) {
    const from = icons[k - 1]!.x, { x, y } = icons[k]!, above = path.at(-1)!.y
    const start = Math.max(above, y - 13)
    path.push({ x: from, y: start })
    if (k === icons.length - 1) bend({ x: from, y: start }, { x: from, y: y - 1 }, { x: from + 3, y }, { x: x - CLEAR, y })
    else bend({ x: from, y: start }, { x: from, y: y + 7 }, { x, y: y + 1 }, { x, y: y + 15 }) // 中间的上级：从图标左下角绕过去，接着往下
  }
  return spread(path, count)
}

/** 沿着折线重新取点，隔得一样远 */
function spread(path: Point[], count: number): Point[] {
  const far = [0]
  for (let i = 1; i < path.length; i++) far.push(far[i - 1]! + Math.hypot(path[i]!.x - path[i - 1]!.x, path[i]!.y - path[i - 1]!.y))
  const all = far.at(-1)!
  let i = 1
  return Array.from({ length: count }, (_, n) => {
    const at = (all * n) / (count - 1)
    while (i < path.length - 1 && far[i]! < at) i++
    const a = path[i - 1]!, b = path[i]!, gap = far[i]! - far[i - 1]!, t = gap ? (at - far[i - 1]!) / gap : 0
    return { x: a.x + (b.x - a.x) * t, y: a.y + (b.y - a.y) * t }
  })
}

/** 一串点连成平滑的线 */
export function smooth(points: Point[]) {
  const n = (v: number) => v.toFixed(1)
  let d = `M${n(points[0]!.x)} ${n(points[0]!.y)}`
  for (let i = 1; i < points.length - 1; i++) {
    const p = points[i]!, q = points[i + 1]!
    d += `Q${n(p.x)} ${n(p.y)} ${n((p.x + q.x) / 2)} ${n((p.y + q.y) / 2)}`
  }
  const last = points.at(-1)!
  return `${d}L${n(last.x)} ${n(last.y)}`
}
