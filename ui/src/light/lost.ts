// 显卡重启、画布开得太多时，浏览器会收走画布，在原处画一块白底和一张哭脸。收走的先藏起来，还回来再露出来。
// 这两个事件不冒泡，但在文档上抢先听得到，所以一处就管住整页，xterm 自己建的画布也算
export function hideLost(page: Document) {
  const on = (name: string, visibility: string) => page.addEventListener(name, (e) => { (e.target as HTMLElement).style.visibility = visibility }, true)
  on('webglcontextlost', 'hidden')
  on('webglcontextrestored', '')
}
