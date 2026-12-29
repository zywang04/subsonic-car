import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'

export default defineConfig(({ mode }) => {
  const port = loadEnv(mode, '.', 'API_PORT').API_PORT || '8080'
  if (!/^[1-9]\d{0,4}$/.test(port) || Number(port) > 65535) {
    throw new Error('API_PORT must be an integer from 1 to 65535')
  }
  const target = `http://127.0.0.1:${port}`
  return {
    plugins: [vue()],
    server: {
      host: 'localhost',
      port: 5173,
      strictPort: true,
      proxy: {
        '^/(api|media)(/|\\?|$)': target,
        '^/(healthz|readyz)(\\?|$)': target,
      },
    },
  }
})
