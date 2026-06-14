import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig({
  plugins: [vue()],
  server: {
    host: '0.0.0.0',
    port: 5173,
    proxy: {
      '/healthz': 'http://127.0.0.1:8080',
      '/auth': 'http://127.0.0.1:8080',
      '/admin': 'http://127.0.0.1:8080',
      '/internal': 'http://127.0.0.1:8080',
      '/mcp': 'http://127.0.0.1:8080',
      '/oauth': 'http://127.0.0.1:8080'
    }
  }
})
