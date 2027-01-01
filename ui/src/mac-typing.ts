// Mac 上输入法打的字，有两处 xterm 6.0.0 会弄错，在它收到事件之前先处理：
// 一、输入法直接给的字（？！：这些），WebKit 先报 input 再报 keydown。xterm 以为 keydown 一定在前，手上还按着 Shift
//    或上一个键没松时，就把字当成重复的扔了（xtermjs/xterm.js#6144、#6045）。这些字改由这里发。
// 二、打着拼音切到英文，系统把拼音串原样上屏，连音节之间的空格也带上，he llo 要还原成 hello。
//    同一串字还可能来两遍：上屏以后系统又补报一次；或者按到 ⌘，xterm 先发一遍，上屏时再发一遍（xtermjs/xterm.js#6244）。

const MODIFIERS = [16, 17, 18, 20, 91, 93]
/** 上屏以后这么久之内，又来一串同样的字，算系统补报的 */
const ECHO_MS = 500

const bare = (s: string) => s.replace(/[ \u00a0\u2006]/g, '')

/** 去掉拼音串里分音节的空格。U+2006 只有输入法会放；普通空格要整串都是字母、和没选字时一模一样才算 */
export function joinSyllables(text: string, preedit: string): string {
  const joined = text.replaceAll('\u2006', '')
  return text === preedit && /^[A-Za-z']+([ \u00a0]+[A-Za-z']+)+$/.test(joined) ? joined.replace(/[ \u00a0]/g, '') : joined
}

/** root 是 xterm 输入框外面的元素，在它那儿先截住；send 发出一段打的字，clear 清掉框里剩下的 */
export function macTyping(root: HTMLElement, box: HTMLTextAreaElement, send: (d: string) => void, clear: () => void) {
  let composing = false, start = 0, preedit = ''
  /** 刚上屏，xterm 还没来取：这时进框的字它会一起取走 */
  let settling = false
  /** 这个键由 xterm 自己发，它带出来的 input 和 keydown 在同一轮里 */
  let xtermKey = false
  /** 刚替输入法发了一个字，它的 keydown 还在后面 */
  let sent = false
  /** 刚上屏的字（不算空格），再来一遍就不要；打了别的就忘掉 */
  let landed = '', landedAt = 0
  const echoed = (data: string) => landed !== '' && bare(data) === landed && Date.now() - landedAt < ECHO_MS
  const on = <K extends keyof HTMLElementEventMap>(type: K, fn: (e: HTMLElementEventMap[K]) => void) =>
    root.addEventListener(type, (e) => { if (e.target === box) fn(e) }, true)

  on('compositionstart', () => { composing = true; start = box.value.length; preedit = ''; landed = '' })
  on('compositionupdate', (e) => { preedit = e.data })
  on('compositionend', (e) => {
    composing = false
    settling = true
    landed = bare(e.data ?? '')
    landedAt = Date.now()
    // xterm 也是等 0 毫秒再取字；这里先收到事件，排在它前面
    setTimeout(() => {
      settling = false
      if (composing) return
      const text = box.value.slice(start), joined = joinSyllables(text, preedit)
      if (joined !== text) box.value = box.value.slice(0, start) + joined
    }, 0)
  })
  on('keydown', (e) => {
    if (MODIFIERS.includes(e.keyCode)) {
      // 还没上屏，别让 xterm 抢先发
      if (composing || settling) e.stopPropagation()
    } else if (e.keyCode === 229) {
      // 字已经发了，不让 xterm 再去比框里多了什么
      if (sent && !composing) e.stopPropagation()
      sent = false
    } else {
      landed = ''
      xtermKey = true
      setTimeout(() => { xtermKey = false }, 0)
    }
  })
  on('input', (event) => {
    const e = event as InputEvent
    if (composing || xtermKey || e.inputType !== 'insertText' || !e.data) return
    e.stopPropagation()
    if (echoed(e.data)) {
      landed = ''
      box.value = box.value.slice(0, -e.data.length)
      return
    }
    if (settling) return
    landed = ''
    sent = true
    send(e.data)
    setTimeout(clear, 0)
  })
}
