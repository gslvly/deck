// 目录树里的 Ctrl+Z。键盘焦点一直在终端，所以按最后点的是哪里来分：刚点过目录树就撤销文件操作，点了别处或打了别的字就还给终端、编辑框
const MODIFIERS = ['Control', 'Shift', 'Alt', 'Meta']

export class UndoKey {
  /** 有没有可以撤销的，外壳告诉的 */
  available = false
  private armed = false

  constructor(private trees: HTMLElement, undo: () => void) {
    addEventListener('mousedown', (e) => { this.armed = this.available && trees.contains(e.target as Node) }, true)
    addEventListener('keydown', (e) => {
      if (!this.armed || MODIFIERS.includes(e.key)) return
      // 正在输入框里打字，撤的是字。目录树里填名字的不算点了别处
      if (e.target instanceof HTMLInputElement) {
        this.armed = this.trees.contains(e.target)
        return
      }
      if (e.code !== 'KeyZ' || !e.ctrlKey || e.shiftKey || e.altKey) {
        this.armed = false
        return
      }
      // 撤完了还多按的也拦下，不然会把终端里的程序挂到后台
      e.preventDefault()
      e.stopImmediatePropagation()
      if (!e.repeat) undo()
    }, true)
  }

  /** 刚做完一次新建、粘贴或删除，不用再点一下目录树 */
  arm() { this.armed = true }
}
