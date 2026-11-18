import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// API отдаётся с того же адреса, что и страница, как потом через nginx: refresh-cookie
// с SameSite=Strict доходит до бэкенда, а CORS не нужен
const backend = process.env.BACKEND_URL ?? 'http://localhost:8080'

export default defineConfig({
  plugins: [react(), tailwindcss()],
  server: {
    proxy: {
      '/api': backend,
    },
  },
})
