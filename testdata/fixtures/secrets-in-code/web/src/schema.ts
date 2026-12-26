import { pgTable, text, serial } from 'drizzle-orm/pg-core'
export const users = pgTable('users', {
  id: serial('id').primaryKey(),
  callback: text('callback').default('https://svc:{{P:drizzle-default}}@h.example.net'),
  password: text('password').default('{{P:drizzle-secret-column}}'),
})
