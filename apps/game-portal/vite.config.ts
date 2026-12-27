import { fileURLToPath, URL } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

export default defineConfig({
  cacheDir: fileURLToPath(new URL('./.vite', import.meta.url)),
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) },
    dedupe: ['react', 'react-dom'],
  },
  server: {
    port: 5180,
    proxy: {
      '/api': { target: process.env.VITE_API_PROXY || 'http://127.0.0.1:10000', changeOrigin: true, ws: true },
      '/ws': { target: process.env.VITE_API_PROXY || 'http://127.0.0.1:10000', changeOrigin: true, ws: true },
    },
  },
})
