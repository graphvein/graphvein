import { closed } from '@t212/shared';
import type { Context } from './context';

// No Prisma client: these objects only have methods of the same names.
export async function caller(ctx: Context) {
  return ctx.caller.note.create({ text: '' });
}
export async function plain(client: any) {
  return client.user.findMany();
}
export async function made() {
  const prisma = fake();
  return prisma.note.findMany();
}
export async function helper() {
  return closed().note.count();
}
function fake() { return { note: { findMany: async () => [] } }; }
