import vue from '@vitejs/plugin-vue'
import { defineConfig } from 'vitest/config'

// The build is embedded in the Go binary (go:embed): see internal/web/dist.
export default defineConfig({
  plugins: [vue()],
  build: {
    outDir: '../server/internal/web/dist',
    emptyOutDir: true,
  },
  server: {
    proxy: {
      '/api': 'http://localhost:8080',
      '/healthz': 'http://localhost:8080',
      // Public link pages are rendered by the server.
      '/p/': 'http://localhost:8080',
      '/pub-static': 'http://localhost:8080',
    },
  },
  test: {
    environment: 'jsdom',
  },
})
