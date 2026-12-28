// Trap: a sentence that shows a form.
export const hint = 'Expected format: postgresql://user:password@host:5432/db';
export const placeholder = 'postgresql://user:password@localhost:5432/db';
export const secret = process.env.APP_SECRET || 'planted-fallback-1';
export const other = process.env.API_TOKEN ?? `planted-fallback-2`;
export const tmdb = { api_key: 'planted0key1with2digits3' };
export const client = connect('mysql://root:planted-code-1@db.internal:3306/shop');
export function key(token: string, password: string = 'planted-code-2') {
  return token === 'planted-compared-1' ? password : 'planted-branch-0';
}
type Kind = { token: 'one' | 'two' };
export const schema = { JWT_SECRET: z.string().min(1).default('planted-schema-1') };
