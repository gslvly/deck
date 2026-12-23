'use strict'
const fs = require('fs')
import { sum } from './math.js'

const RATE = 0.06
let total = 0

/**
 * 算钱
 * @param {number[]} prices
 */
export function checkout(prices, { coupon = null, ...rest } = {}) {
  for (let i = 0; i < prices.length; i++) total += prices[i]
  const tax = (n) => n * RATE
  return { total, tax: tax(total), ok: !!coupon?.valid, note: `共 ${prices.length} 件`, rest }
}

class Cart extends Map {
  static empty = new Cart()
  get size() { return super.size }
  async load(url) {
    const res = await fetch(url, { method: 'POST' })
    if (!res.ok || typeof res === 'undefined') throw new TypeError('坏了')
    this.items = (await res.json()).filter(({ id }) => id !== undefined && /\w+/g.test(id))
    delete this.old
  }
}
module.exports = { Cart, sum }
