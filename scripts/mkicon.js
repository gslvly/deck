// 生成 Deck 图标：win/assets/icon.png（256）和 win/assets/icon.ico（16~256 多尺寸，内嵌 PNG）
// 风格：深色克制（与 DESIGN.md 一致）：暗板岩底 + 左侧强调蓝侧栏条 (#4C8DFF) + 终端 > + 琥珀状态点 (#E5A50A)
'use strict';
const fs = require('fs');
const path = require('path');
const zlib = require('zlib');

const CRC_TABLE = (() => {
  const t = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    t[n] = c >>> 0;
  }
  return t;
})();

function crc32(buf) {
  let c = 0xffffffff;
  for (const b of buf) c = CRC_TABLE[(c ^ b) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

function chunk(type, data) {
  const len = Buffer.alloc(4);
  len.writeUInt32BE(data.length);
  const td = Buffer.concat([Buffer.from(type), data]);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(td));
  return Buffer.concat([len, td, crc]);
}

function png(size, rgba) {
  const raw = Buffer.alloc((size * 4 + 1) * size);
  for (let y = 0; y < size; y++) {
    raw[y * (size * 4 + 1)] = 0;
    rgba.copy(raw, y * (size * 4 + 1) + 1, y * size * 4, (y + 1) * size * 4);
  }
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(size, 0);
  ihdr.writeUInt32BE(size, 4);
  ihdr[8] = 8;
  ihdr[9] = 6;
  ihdr[10] = 0;
  ihdr[11] = 0;
  ihdr[12] = 0;
  return Buffer.concat([
    Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]),
    chunk('IHDR', ihdr),
    chunk('IDAT', zlib.deflateSync(raw, { level: 9 })),
    chunk('IEND', Buffer.alloc(0)),
  ]);
}

function segDist(px, py, ax, ay, bx, by) {
  const dx = bx - ax;
  const dy = by - ay;
  const t = Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / (dx * dx + dy * dy)));
  return Math.hypot(px - (ax + t * dx), py - (ay + t * dy));
}

function inRoundRect(x, y, x0, y0, x1, y1, r) {
  if (x < x0 || x > x1 || y < y0 || y > y1) return false;
  const rx = Math.min(r, (x1 - x0) / 2);
  const ry = Math.min(r, (y1 - y0) / 2);
  const cr = Math.min(rx, ry);
  const cx = Math.min(Math.max(x, x0 + cr), x1 - cr);
  const cy = Math.min(Math.max(y, y0 + cr), y1 - cr);
  return Math.hypot(x - cx, y - cy) <= cr;
}

function lerp(a, b, t) {
  return Math.round(a + (b - a) * t);
}

// 在 0..1 坐标系里描述 Deck 图形
function sample(u, v) {
  const m = 0.04;
  if (!inRoundRect(u, v, m, m, 1 - m, 1 - m, 0.21)) {
    return [0, 0, 0, 0];
  }

  // 深色板岩底 + 细腻斜向渐变
  const t = Math.max(0, Math.min(1, u * 0.45 + v * 0.55));
  let col = [lerp(0x1e, 0x11, t), lerp(0x22, 0x13, t), lerp(0x2e, 0x1a, t), 255];

  // 外圈细边框（轻微金属高光）
  if (!inRoundRect(u, v, m + 0.022, m + 0.022, 1 - m - 0.022, 1 - m - 0.022, 0.19)) {
    const rim = Math.max(0, Math.min(1, 1 - (u + v) * 0.5));
    col = [lerp(0x2b, 0x46, rim), lerp(0x31, 0x52, rim), lerp(0x42, 0x6b, rim), 255];
    return col;
  }

  // 右半区终端面板轻微暗沉层次（呼应左侧栏 + 右侧会话区）
  if (inRoundRect(u, v, 0.33, 0.14, 0.87, 0.86, 0.10)) {
    col = [0x0c, 0x0e, 0x13, 255];
  }

  // 左侧工作台强调蓝竖条（#4C8DFF，同时呼应侧栏高亮条与抽象的 "D" 竖笔）
  if (inRoundRect(u, v, 0.17, 0.20, 0.26, 0.80, 0.045)) {
    const bt = (v - 0.20) / 0.60;
    return [lerp(0x5e, 0x3a, bt), lerp(0x9c, 0x7b, bt), 0xff, 255];
  }

  // 终端提示符 ">" 折线（纯净冷白 #EFF3FA）
  const stroke = 0.084;
  const d1 = segDist(u, v, 0.43, 0.34, 0.60, 0.51);
  const d2 = segDist(u, v, 0.60, 0.51, 0.43, 0.68);
  if (d1 <= stroke / 2 || d2 <= stroke / 2) {
    return [0xef, 0xf3, 0xfa, 255];
  }

  // 右下角极简光标横杠（柔和浅蓝灰）
  if (inRoundRect(u, v, 0.60, 0.645, 0.78, 0.72, 0.036)) {
    return [0x8b, 0xb4, 0xff, 255];
  }

  // 右上角智能体提醒圆点：琥珀 #E5A50A（Deck 标志性状态色）
  const dotDist = Math.hypot(u - 0.755, v - 0.275);
  if (dotDist <= 0.068) {
    const dt = Math.min(1, dotDist / 0.068);
    return [lerp(0xf5, 0xd8, dt), lerp(0xb9, 0x94, dt), lerp(0x20, 0x06, dt), 255];
  }

  return col;
}

function render(size) {
  const ss = size <= 32 ? 6 : 4;
  const buf = Buffer.alloc(size * size * 4);
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      let r = 0, g = 0, b = 0, a = 0;
      for (let sy = 0; sy < ss; sy++) {
        for (let sx = 0; sx < ss; sx++) {
          const c = sample((x + (sx + 0.5) / ss) / size, (y + (sy + 0.5) / ss) / size);
          r += c[0] * c[3];
          g += c[1] * c[3];
          b += c[2] * c[3];
          a += c[3];
        }
      }
      const i = (y * size + x) * 4;
      if (a > 0) {
        buf[i] = Math.round(r / a);
        buf[i + 1] = Math.round(g / a);
        buf[i + 2] = Math.round(b / a);
      }
      buf[i + 3] = Math.round(a / (ss * ss));
    }
  }
  return png(size, buf);
}

const out = process.argv[2] || path.join(__dirname, '..', 'win', 'assets');
fs.mkdirSync(out, { recursive: true });
const sizes = [16, 20, 24, 32, 40, 48, 64, 128, 256];
const pngs = sizes.map(render);
fs.writeFileSync(path.join(out, 'icon.png'), pngs[pngs.length - 1]);

const header = Buffer.alloc(6);
header.writeUInt16LE(0, 0);
header.writeUInt16LE(1, 2);
header.writeUInt16LE(sizes.length, 4);
let offset = 6 + 16 * sizes.length;
const dir = sizes.map((s, i) => {
  const e = Buffer.alloc(16);
  e[0] = s >= 256 ? 0 : s;
  e[1] = s >= 256 ? 0 : s;
  e[2] = 0;
  e[3] = 0;
  e.writeUInt16LE(1, 4);
  e.writeUInt16LE(32, 6);
  e.writeUInt32LE(pngs[i].length, 8);
  e.writeUInt32LE(offset, 12);
  offset += pngs[i].length;
  return e;
});
fs.writeFileSync(path.join(out, 'icon.ico'), Buffer.concat([header, ...dir, ...pngs]));
console.log('Deck icon written to', out);
