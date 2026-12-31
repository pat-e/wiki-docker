import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
  },
  server: {
    proxy: {
      '/api': { target: process.env.WIKI_API ?? 'http://localhost:8080', ws: true },
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    chunkSizeWarningLimit: 700,
    rollupOptions: {
      output: {
        manualChunks(id) {
          if (!id.includes('node_modules')) return
          if (/highlight\.js|lowlight/.test(id)) return 'highlight'
          if (/prosemirror|@tiptap|linkifyjs|yjs|y-protocols|lib0/.test(id)) return 'editor'
          if (/\/react(-dom|-router|-router-dom)?\/|scheduler/.test(id)) return 'react'
        },
      },
    },
  },
})
