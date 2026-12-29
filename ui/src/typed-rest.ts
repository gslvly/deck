// 清掉 xterm 隐藏输入框里剩下的字。空格、大写字母、上屏的汉字发出去以后还留在框里，右键会把选中的整段也放进去，
// xterm 只在回车、Ctrl+C 和失去焦点时清。微软拼音打第二个字母起会把整个框换掉，xterm 却还按原来的位置往后取，
// 剩了几个字，打出来的汉字就少几个，剩得多就一个也打不出来（xtermjs/xterm.js#6049，等它修好就可以删掉这个文件）。

/** 要在 xterm 接好自己的事件以后再调用：它也是等 0 毫秒再取字，得排在它后面清。返回的函数是马上清 */
export function sweepTyped(box: HTMLTextAreaElement): () => void {
  let composing = false, timer: ReturnType<typeof setTimeout> | undefined
  const clear = () => { if (!composing && box.value) box.value = '' }
  const later = () => {
    clearTimeout(timer)
    timer = setTimeout(clear, 0)
  }
  box.addEventListener('compositionstart', () => { composing = true; clearTimeout(timer) })
  box.addEventListener('compositionend', () => { composing = false; later() })
  box.addEventListener('input', () => { if (!composing) later() })
  // 229 是输入法接手了这个键：xterm 记下了框里现在的字，等会儿要比，这时清掉会被它当成退格
  box.addEventListener('keydown', (e) => { if (e.keyCode === 229) clearTimeout(timer) })
  return clear
}
