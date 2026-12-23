// 界面跑在哪种电脑上。只管按键和叫法；bridge 在哪（WSL、本机、以后的 SSH）是外壳的事，和这里无关
/** 单测里没有页面，按 Windows 的算 */
export const MAC = typeof document !== 'undefined' && navigator.platform.startsWith('Mac')
export const FILE_MANAGER = MAC ? '访达' : '资源管理器'

type Keys = Pick<KeyboardEvent, 'ctrlKey' | 'metaKey' | 'shiftKey' | 'altKey'>
/** 只按着 Ctrl（Mac 上是 ⌘），没带别的 */
export const command = (e: Keys, mac = MAC) => !e.shiftKey && !e.altKey && (mac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey)
/** 管终端标签的那几个：Ctrl+Shift+T，Mac 上是 ⌘T */
export const tabCommand = (e: Keys, mac = MAC) => (mac ? command(e, mac) : e.ctrlKey && e.shiftKey)
/** 提示里写的按键 */
export const keyName = (key: string, tab = false, mac = MAC) => (mac ? `⌘${key}` : `Ctrl+${tab ? 'Shift+' : ''}${key}`)
