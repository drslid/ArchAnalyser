import { defineConfig, type Plugin } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'
import { writeFileSync } from 'node:fs'

// Vite empties dist/ on build: keep the placeholder that go:embed needs on a fresh clone.
const keepPlaceholder: Plugin = {
  name: 'keep-gitkeep',
  closeBundle() {
    writeFileSync(new globalThis.URL('./dist/.gitkeep', import.meta.url), '')
  },
}

const api = process.env.API_PROXY || 'http://localhost:8080'

export default defineConfig({
  plugins: [react(), tailwindcss(), keepPlaceholder],
  build: { outDir: 'dist', emptyOutDir: true, chunkSizeWarningLimit: 2000 },
  server: {
    port: 5173,
    proxy: { '/api': { target: api, changeOrigin: false }, '/mcp': { target: api } },
  },
})
