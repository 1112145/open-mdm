import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vite'
import { guide } from './guide.js'

const server = 'http://127.0.0.1:8080'

export default defineConfig({
  plugins: [vue(), guide()],
  server: {
    proxy: { '/api': server, '/auth': server },
    fs: { allow: ['.', '../docs'] },
  },
})
