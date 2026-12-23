// 从资源管理器往目录树里拖文件：指着哪个文件夹就标出哪个，停一会儿自动展开，放下后记住是哪个。
// 页面拿不到文件的路径，由外壳随后送来
import { TreeNode } from './tree'

const HOVER_MS = 600

export class FileDrop {
  private over?: TreeNode
  private landed?: TreeNode
  private timer = 0

  /** blank：指着空白处时算哪个文件夹 */
  constructor(trees: HTMLElement, private blank: () => TreeNode | undefined) {
    trees.addEventListener('dragover', (e) => {
      if (!e.dataTransfer?.types.includes('Files')) return
      const node = TreeNode.at(e.target as Element)
      this.aim((node?.dir ? node : node?.parent) ?? this.blank())
      // Wails 只收落在带这个标记的元素上的文件，没有它鼠标就显示「禁止」
      trees.toggleAttribute('data-file-drop-target', !!this.over)
    })
    trees.addEventListener('dragleave', (e) => { if (!trees.contains(e.relatedTarget as Node | null)) this.aim() })
    trees.addEventListener('drop', () => { this.landed = this.over; this.aim() })
  }

  /** 刚才放在了哪个文件夹上，只能取一次 */
  take() {
    const dir = this.landed
    this.landed = undefined
    return dir
  }

  private aim(dir?: TreeNode) {
    if (dir === this.over) return
    clearTimeout(this.timer)
    this.over?.el.classList.remove('dropping')
    this.over = dir
    if (!dir) return
    dir.el.classList.add('dropping')
    this.timer = window.setTimeout(() => dir.toggle(true), HOVER_MS)
  }
}
