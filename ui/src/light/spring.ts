// 弹簧：给个目标，自己追过去，路上换目标也不会顿一下。每步直接用算好的解，帧率高低走的路都一样
export class Spring {
  value: number
  target: number
  velocity = 0
  /** 越大追得越快 */
  speed: number
  private damping: number

  /** damping 是 1 时不回弹，越小晃得越久 */
  constructor(value: number, speed = 24, damping = 1) {
    this.value = this.target = value
    this.speed = speed
    this.damping = damping
  }

  jump(value: number) { this.value = this.target = value; this.velocity = 0 }

  /** 过了 dt 秒。返回还动不动 */
  step(dt: number) {
    const { speed: w, damping: z } = this, x = this.value - this.target, v = this.velocity
    if (Math.abs(x) < 0.01 && Math.abs(v) < 0.1) {
      this.jump(this.target)
      return false
    }
    if (z >= 1) {
      const k = Math.exp(-w * dt), c = v + w * x
      this.value = this.target + k * (x + c * dt)
      this.velocity = k * (v - w * dt * c)
    } else {
      const d = w * Math.sqrt(1 - z * z), k = Math.exp(-z * w * dt), b = (v + z * w * x) / d, cos = Math.cos(d * dt), sin = Math.sin(d * dt)
      this.value = this.target + k * (x * cos + b * sin)
      this.velocity = k * (v * cos - (z * w * b + d * x) * sin)
    }
    return true
  }
}

/** 朝目标靠过去一点，time 秒走掉六成 */
export const ease = (now: number, target: number, dt: number, time: number) => target + (now - target) * Math.exp(-dt / time)
