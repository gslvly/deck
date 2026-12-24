// 把目录树里的一行放进某个文件夹，会怎样。只管判断，不管画和做

export interface Item { machine: string; path: string; dir: boolean; /** 工作台那一行 */ root: boolean }
/** 空的就是不能放 */
export type Put = 'move' | 'copy' | ''

const parent = (path: string) => path.slice(0, path.lastIndexOf('/')) || '/'
const within = (path: string, dir: string) => path === dir || path.startsWith(`${dir.replace(/\/$/, '')}/`)

/** copy：按着「复制」的键。不同机器之间总是复制；工作台那一行不能移走，只能复制 */
export function putInto(item: Item, machine: string, dir: string, copy: boolean): Put {
  if (item.machine !== machine) return 'copy'
  if (item.dir && within(dir, item.path)) return ''
  if (copy) return 'copy'
  return item.root || parent(item.path) === dir ? '' : 'move'
}
