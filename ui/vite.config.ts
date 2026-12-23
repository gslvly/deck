import { gzipSync } from 'node:zlib'
import { defineConfig, type Plugin } from 'vite'

/** 语法文件大，压缩了再放进安装包，用到时在 Worker 里解开（highlight/worker.ts） */
export const smallGrammars = (): Plugin => ({
  name: 'small-grammars', enforce: 'post',
  generateBundle(_options, bundle) {
    for (const file of Object.values(bundle)) {
      if (file.type !== 'asset' || !file.originalFileNames.some((name) => /packs\/.*\.wasm$/.test(name)) || (file.source[0] === 0x1f)) continue
      file.source = gzipSync(file.source, { level: 9 })
    }
  },
})

// 两个页面：主窗口（index）和右下角入口（dock）
export default defineConfig({
  worker: { format: 'es', plugins: () => [smallGrammars()] }, plugins: [smallGrammars()],
  build: { target: 'esnext', emptyOutDir: false, rolldownOptions: { input: ['index.html', 'dock.html'] } },
})
