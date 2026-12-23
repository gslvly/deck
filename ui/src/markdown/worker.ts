// 大文件在后台切，不卡界面；切完就结束，内存全还回去
import { outline } from './outline.ts'

self.onmessage = (e: MessageEvent<string>) => self.postMessage(outline(e.data))
