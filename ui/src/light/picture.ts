// 一帧光长什么样：算的（weave.ts、标题栏）和画的（stage.ts）都照着它说话

/** 时间、相位走一圈就归零：数字一直涨下去，显卡算出来会抖 */
export const LAP = 40 * Math.PI

export type Rgb = readonly [number, number, number]
export interface Box { x: number; y: number; w: number; h: number }
export interface Strand {
  tint: Rgb
  /** 线扭到背面时的颜色 */
  shade: Rgb
  /** 多亮，1 是平常。刚出现、要消失时慢慢变 */
  presence: number
  /** 在圈那里多亮。圈只由最要紧的那种会话来亮，颜色才不混 */
  mark: number
  /** 摆得多厉害，0 是一根静止的线 */
  energy: number
  /** 流到哪了，走满 LAP 归零 */
  phase: number
  seed: number
}
export interface Pane { box: Box; tint: Rgb; power: number }
export interface Picture {
  time: number
  mark: { x: number; y: number; r: number }
  /** 状态文字右边、第一个标签左边、最后一个标签右边、光丝尽头，尽头前面多长一段开始淡掉 */
  road: { text: number; from: number; to: number; end: number; fade?: number }
  /** 摆幅和波长是平常的几倍，圈的左边放开多少。不给就是标题栏里的样子 */
  sway?: { size: number; length: number; left: number }
  /** 光丝穿过标签时的高度 */
  level: number
  strands: Strand[]
  /** 放标签的那条磨砂玻璃 */
  tray?: Box
  tabs?: Pane[]
  /** 标签露得出来的那一段，两头淡掉，滚出去的不画。不给就是都露着 */
  view?: { left: number; right: number }
  lens?: Pane & { on: number }
  /** 下面那块屏的上沿，激活的标签把光漏到那里 */
  floor?: { left: number; right: number; y: number }
  /** 刚打开时一笔一笔画出来，画到多远 */
  reach: number
  pluck?: { x: number; by: number; width: number }
}
