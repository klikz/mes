import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

export default defineConfig(({ mode }) => {
  // Backend porti loyiha ildizidagi .env dan olinadi (muhit o'zgaruvchisi PORT ustun, backend'dagi kabi).
  const env = loadEnv(mode, '..', '') // npm skriptlari web/ ichida ishlaydi
  const apiPort = env.PORT?.trim() || '8080'

  return {
    plugins: [react(), tailwindcss()],
    server: {
      port: 5173,
      proxy: { '/api': { target: `http://localhost:${apiPort}`, ws: true } },
    },
  }
})
