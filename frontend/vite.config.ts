import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import svgLoader from 'vite-svg-loader'
import { APP_TITLE } from './src/config/brand'
import { frameLibrary } from './vite/frameLibrary'

// https://vite.dev/config/
export default defineConfig({
  plugins: [
    vue(),
    svgLoader(),
    frameLibrary(),
    // index.html's <title> comes from config/brand.ts — no second copy of the name (D25).
    { name: 'app-title', transformIndexHtml: (html) => html.replaceAll('%APP_TITLE%', APP_TITLE) },
  ],
  base: '/admin/',
  server: {
    // Only the visual suite sets this: 8 workers hitting a cold dev server make the first load of a lazy view slower than
    // the 5 s a locator waits (assistant-canvas failed 3 of 3 runs without it, 0 of 3 with it; docs/learnings/admin-ui.md,
    // 2026-12-10), so the server compiles every view before the first test runs.
    warmup: process.env.VISUAL_WARMUP ? { clientFiles: ['./src/main.ts', './src/**/*.vue'] } : undefined,
    proxy: {
      '/admin/api': {
        target: 'http://127.0.0.1:4001',
        changeOrigin: true
      },
    }
  },
  build: {
    outDir: '../backend/internal/transport/http/frontend_dist',
    emptyOutDir: true
  }
})
