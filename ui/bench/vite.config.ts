import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vite'
import { smallGrammars } from '../vite.config.ts'

// 测量用的页面，打包方式和正式的一样，只是输出到别处
export default defineConfig({
  root: fileURLToPath(new URL('.', import.meta.url)),
  worker: { format: 'es', plugins: () => [smallGrammars()] }, plugins: [smallGrammars()],
  build: { target: 'esnext', outDir: 'shell/dist', emptyOutDir: false },
})
