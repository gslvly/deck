// 自测看得见的光：标题栏画出来没有、颜色跟着状态变没有、目录树里的线流到指着的那行没有、停着时光点有没有接着跑、画布被收走时露不露馅
import { sleep, until } from './selftest'

type Rgb = [number, number, number]
const bar = () => document.querySelector<HTMLElement>('#top')!

/** 标题栏上一块地方的平均颜色，连着看几帧，取最亮的。
 *  画布交给屏幕以后就空了，得等这一帧都画完、还没交出去时读：每帧动一下探针的大小，浏览器正好在那时候通知 */
function sample(x: number, y: number, w: number, h: number) {
  const canvas = bar().querySelector('canvas')!, k = devicePixelRatio, c = new OffscreenCanvas(w, h).getContext('2d', { willReadFrequently: true })!
  const { promise, resolve } = Promise.withResolvers<Rgb>()
  let best: Rgb = [0, 0, 0], left = 20
  const probe = document.body.appendChild(document.createElement('i'))
  probe.style.cssText = 'position: fixed; height: 1px;'
  const nudge = () => { probe.style.width = `${1 + (left % 2)}px` }
  const drawn = new ResizeObserver(() => {
    c.clearRect(0, 0, w, h)
    c.drawImage(canvas, x * k, y * k, w * k, h * k, 0, 0, w, h)
    const { data } = c.getImageData(0, 0, w, h), sum: Rgb = [0, 0, 0]
    for (let i = 0; i < data.length; i++) if (i % 4 < 3) sum[(i % 4) as 0 | 1 | 2] += (data[i]! * data[i - (i % 4) + 3]!) / 255
    const now = sum.map((v) => Math.round(v / (w * h))) as Rgb
    if (bright(now) > bright(best)) best = now
    if (left--) return void requestAnimationFrame(nudge)
    drawn.disconnect()
    probe.remove()
    resolve(best)
  })
  nudge()
  drawn.observe(probe)
  return promise
}
/** 左上角那个圈 */
export const ring = () => sample(12, 8, 28, 28)
export const glowOf = (e: HTMLElement) => { const r = e.getBoundingClientRect(); return sample(Math.round(r.x), Math.round(r.y), Math.round(r.width), Math.round(r.height)) }
export const bright = ([r, g, b]: Rgb) => r + g + b
/** 显卡画不了，换成了不带光的样子 */
export const flat = () => bar().classList.contains('flat')

/** 鼠标指着一行：底块过去，光丝的末梢停在它的图标左边 */
export async function vineTest(row: HTMLElement) {
  const trees = document.getElementById('trees')!, line = trees.querySelector('.vine .line')!
  row.dispatchEvent(new PointerEvent('pointermove', { bubbles: true }))
  await until('光丝流到指着的那行', () => {
    const end = /L([\d.]+) ([\d.]+)$/.exec(line.getAttribute('d') ?? ''), icon = row.querySelector('.icon')!.getBoundingClientRect(), box = trees.getBoundingClientRect()
    const shown = ['.vine', '.glide'].every((c) => trees.querySelector(c)!.classList.contains('on'))
    return shown && !!end && Math.abs(Number(end[2]) - (icon.y + icon.height / 2 - box.y + trees.scrollTop)) < 2 && Math.abs(Number(end[1]) - (icon.x - box.x)) < 6
  }, 3000)
  const run = trees.querySelector('.vine .run')!, resting = () => run.getAttribute('opacity') === '0'
  await until('光点跑完一趟', resting, 3000)
  await until('鼠标停着，光点接着跑下一趟', () => !resting(), 3000)
}

/** 浏览器收走画布时会在原处画白底和哭脸：标题栏和终端上的都要藏起来，还回来再露出来接着画 */
export async function lostTest(shot: () => Promise<unknown>) {
  const all = [bar().querySelector('canvas')!, ...document.querySelectorAll<HTMLCanvasElement>('.term.active canvas')]
  const lit = all.flatMap((el) => { const gl = el.getContext('webgl2'); return gl ? [{ el, gl, power: gl.getExtension('WEBGL_lose_context')! }] : [] })
  if (lit.length !== 2) throw new Error(`应该有标题栏、终端两块画布，找到 ${lit.length} 块`)
  const seen = () => lit.filter(({ el }) => getComputedStyle(el).visibility === 'visible').length
  for (const { power } of lit) power.loseContext()
  await until('标题栏换成不带光的样子', flat, 2000)
  await shot()
  if (seen()) throw new Error('收走的画布还露着')
  for (const { power } of lit) power.restoreContext()
  await until('画布还回来', () => !flat() && seen() === 2 && lit.every(({ gl }) => !gl.isContextLost()), 2000)
  await sleep(300)
  if (bright(await ring()) <= 40) throw new Error('画布还回来以后没接着画')
}
