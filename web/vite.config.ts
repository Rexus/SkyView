import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

const backend = 'http://127.0.0.1:8080'

export default defineConfig({
  base: './',
  plugins: [react()],
  server: {
    port: 5173,
    host: '127.0.0.1',
    proxy: {
      '/api': backend,
      '/LICENSE': backend,
      '/CREDITS.md': backend,
    },
  },
  build: {
    outDir: '../internal/server/dist',
    emptyOutDir: true,
  },
})
