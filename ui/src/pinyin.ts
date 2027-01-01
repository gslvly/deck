// 打着拼音切到英文，系统把拼音串原样上屏，连音节之间的空格也带上，he llo 要还原成 hello

/** 去掉拼音串里分音节的空格。U+2006 只有输入法会放；普通空格要整串都是字母、和没选字时一模一样才算 */
export function joinSyllables(text: string, preedit: string): string {
  const joined = text.replaceAll('\u2006', '')
  return text === preedit && /^[A-Za-z']+([ \u00a0]+[A-Za-z']+)+$/.test(joined) ? joined.replace(/[ \u00a0]/g, '') : joined
}

/** 要在终端接事件之前调用，才能先听到。返回的函数把终端发出来的字换成去掉空格的：上屏的字是在 compositionend 里当场发的，只管那一下 */
export function pinyin(root: HTMLElement): (d: string) => string {
  let preedit = '', landed = ''
  root.addEventListener('compositionstart', () => { preedit = '' }, true)
  root.addEventListener('compositionupdate', (e) => { preedit = e.data }, true)
  root.addEventListener('compositionend', (e) => {
    landed = e.data
    setTimeout(() => { landed = '' }, 0)
  }, true)
  return (d) => (landed && d === landed ? joinSyllables(d, preedit) : d)
}
