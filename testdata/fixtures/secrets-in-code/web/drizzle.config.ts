import { defineConfig } from 'drizzle-kit'
export default defineConfig({
  schema: './src/schema.ts', out: './drizzle', dialect: 'postgresql',
  dbCredentials: { url: 'postgres://svc:{{P:drizzle-url}}@db:5432/app', password: '{{P:drizzle-password}}' },
})
