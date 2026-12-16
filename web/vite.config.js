import { cpSync } from 'node:fs'
import { basename } from 'node:path'
import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

// Fonts, character maps and image decoders that PDF.js fetches when a PDF needs them.
const pdfjsFiles = {
  name: 'pdfjs-files',
  apply: 'build',
  closeBundle() {
    for (const dir of ['cmaps', 'standard_fonts', 'wasm']) {
      cpSync(`node_modules/pdfjs-dist/${dir}`, `dist/pdfjs/${dir}`, {
        recursive: true,
        filter: (src) => !/\.wasm$|^quickjs/.test(basename(src)), // WebAssembly is not used
      })
    }
  },
}

export default defineConfig({
  plugins: [vue(), pdfjsFiles],
  server: {
    port: 5173,
    proxy: {
      '/api': 'http://127.0.0.1:10443',
      '/media': 'http://127.0.0.1:10443',
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
  },
})
