// 经 bridge 读写 WSL 里的文件
import type { Bridge } from './bridge'
import type { FormatIO } from './formatter'
import type { FileIO, FileRead, Stamp } from './text-doc'

const IMAGE_MAX = 32 << 20

export interface RemoteFiles extends FileIO, FormatIO {
  /** 整个文件的原始字节，base64；超过 32 MB 的只有开头 */
  readRaw(path: string): Promise<FileRead>
}

export function remoteFiles(bridge: Bridge): RemoteFiles {
  const read = (path: string, args = {}) => bridge.call<FileRead>('read', { path, ...args })
  return {
    read,
    readRaw: (path) => read(path, { raw: true, max: IMAGE_MAX }),
    // 只要时间和大小，内容读 1 个字节就够
    stamp: (path) => read(path, { max: 1 }).catch(async (e) => {
      if ((await bridge.call<{ exists: boolean }>('stat', { path })).exists) throw e
      return null
    }),
    format: (path, text) => bridge.call('format', { path, text }),
    save: (path, text, expect) => bridge.call<Stamp & { conflict?: boolean }>('save', { path, text, ...expect }),
  }
}
