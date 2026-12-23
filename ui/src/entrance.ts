// 窗口从藏着到打开：内容浮上来，光丝重新扫过标题栏。窗口本身的淡入由外壳做（entrance_windows.go），它等这里画好第一帧
export class Entrance {
  constructor(private content: HTMLElement, private sweep: () => void, private painted: () => void) {}

  play() {
    // 藏起来时鼠标多半停在叉上，浏览器会一直当它还在那儿。真的动了鼠标才认
    const root = document.documentElement
    root.classList.add('calm')
    addEventListener('pointermove', () => root.classList.remove('calm'), { once: true })
    this.sweep()
    for (const a of this.content.getAnimations()) a.cancel()
    this.content.animate({ opacity: [0, 1], translate: ['0 18px', '0 0'], scale: [0.975, 1] }, { duration: 520, easing: 'cubic-bezier(.16, 1, .3, 1)' })
    requestAnimationFrame(() => requestAnimationFrame(this.painted))
  }
}
