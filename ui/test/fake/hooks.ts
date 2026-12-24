// 让单测能载入页面的代码：补上没写的 .ts；碰到要真页面的几个，换成假的
import { existsSync } from 'node:fs'
import { registerHooks } from 'node:module'
import { fileURLToPath } from 'node:url'

const FAKES: Record<string, string> = { './terminal': './terminal.ts', './station': './station.ts', './dialog': './dialog.ts' }

registerHooks({
  resolve(name, context, next) {
    if (context.parentURL?.includes('/src/')) {
      if (FAKES[name]) return next(new URL(FAKES[name], import.meta.url).href, context)
      if (name.startsWith('.') && !existsSync(fileURLToPath(new URL(name, context.parentURL)))) return next(`${name}.ts`, context)
    }
    return next(name, context)
  },
})
