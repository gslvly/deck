// 拖着东西指着目录树：算出会放进哪个文件夹，标出来；停一会儿自动展开，靠近上下两头就滚动。从外面拖进来的、在里面拖的都用它
import { TreeNode } from './tree'

const HOVER_MS = 600
/** 离上下两头多近开始滚动 */
const EDGE = 26

export interface AimActions {
  /** 指着空白处时算哪个文件夹，没有就是不能放 */
  blank(at: Element): TreeNode | undefined
  /** 指着折叠起来的一组，停了一会儿 */
  unfold(at: Element): void
}

export class FolderAim {
  over?: TreeNode
  private timer = 0
  private wait?: Element
  private speed = 0
  private frame = 0

  /** onScroll：滚动了，鼠标没动，指着的却换了一行 */
  constructor(private trees: HTMLElement, private actions: AimActions, private onScroll = () => {}) {}

  /** 指着 at 时会放进哪个文件夹：文件算它旁边 */
  find(at: Element) {
    const node = TreeNode.at(at)
    return (node?.dir ? node : node?.parent) ?? this.actions.blank(at)
  }

  /** 标出 dir。at 是鼠标下面的，y 是高度 */
  point(at: Element, y: number, dir?: TreeNode) {
    this.edge(y)
    const wait = dir?.el ?? at.closest('.machine-head') ?? undefined
    if (dir !== this.over) {
      this.over?.el.classList.remove('dropping')
      this.over = dir
      dir?.el.classList.add('dropping')
    }
    if (wait === this.wait) return
    clearTimeout(this.timer)
    this.wait = wait
    if (wait) this.timer = window.setTimeout(() => (dir ? dir.toggle(true) : this.actions.unfold(at)), HOVER_MS)
  }

  /** 移开了、放下了 */
  clear() {
    clearTimeout(this.timer)
    this.over?.el.classList.remove('dropping')
    this.over = this.wait = undefined
    this.speed = 0
  }

  private edge(y: number) {
    const { top, bottom } = this.trees.getBoundingClientRect()
    this.speed = y < top + EDGE ? y - top - EDGE : y > bottom - EDGE ? y - bottom + EDGE : 0
    if (this.speed && !this.frame) this.frame = requestAnimationFrame(() => this.scroll())
  }

  private scroll() {
    this.frame = 0
    if (!this.speed) return
    const was = this.trees.scrollTop
    this.trees.scrollTop += Math.max(-12, Math.min(12, this.speed / 2))
    if (this.trees.scrollTop === was) return
    this.frame = requestAnimationFrame(() => this.scroll())
    this.onScroll()
  }
}
