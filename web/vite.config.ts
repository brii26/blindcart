import { fileURLToPath } from 'node:url'
import tailwindcss from '@tailwindcss/vite'
import { defineConfig, loadEnv } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig(({ command, mode }) => {
  const plugins = [react(), tailwindcss()]
  if (command === 'build') return { plugins }

  const env = loadEnv(
    mode,
    fileURLToPath(new URL('..', import.meta.url)),
    'BLINDCART_',
  )
  const required = (name: string) => {
    const value = env[name]
    if (!value) throw new Error(`missing ${name} (copy .env.example to .env)`)
    return value
  }

  return {
    plugins,
    server: {
      port: Number(required('BLINDCART_WEB_PORT')),
      proxy: {
        '/local': `http://${required('BLINDCART_CLIENT_ADDR')}`,
      },
    },
  }
})
