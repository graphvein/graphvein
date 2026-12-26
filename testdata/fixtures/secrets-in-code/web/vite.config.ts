import { defineConfig } from 'vite'
export default defineConfig({ server: { proxy: { '/api': { target: 'http://svc:{{P:vite-proxy}}@backend:8000' } } } })
