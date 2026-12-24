// 从资源管理器往目录树里拖文件：指着哪个文件夹就标出哪个，放下后记住是哪个。
// 页面拿不到文件的路径，由外壳随后送来
import { FolderAim, type AimActions } from './folder-aim'
import type { TreeNode } from './tree'

export class FileDrop {
  private landed?: TreeNode

  constructor(trees: HTMLElement, actions: AimActions) {
    const aim = new FolderAim(trees, actions)
    trees.addEventListener('dragover', (e) => {
      if (!e.dataTransfer?.types.includes('Files') || document.body.classList.contains('dragging')) return // 目录树自己的那行又回来了，归 row-drag.ts
      const at = e.target as Element
      aim.point(at, e.clientY, aim.find(at))
      // Wails 只收落在带这个标记的元素上的文件，没有它鼠标就显示「禁止」
      trees.toggleAttribute('data-file-drop-target', !!aim.over)
    })
    trees.addEventListener('dragleave', (e) => { if (!trees.contains(e.relatedTarget as Node | null)) aim.clear() })
    trees.addEventListener('drop', () => { this.landed = aim.over; aim.clear() })
  }

  /** 刚才放在了哪个文件夹上，只能取一次 */
  take() {
    const dir = this.landed
    this.landed = undefined
    return dir
  }
}
