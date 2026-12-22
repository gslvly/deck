import { defineConfig } from 'vite'

// 两个页面：主窗口（index）和右下角入口（dock）
export default defineConfig({ build: { target: 'esnext', emptyOutDir: false, rolldownOptions: { input: ['index.html', 'dock.html'] } } })
