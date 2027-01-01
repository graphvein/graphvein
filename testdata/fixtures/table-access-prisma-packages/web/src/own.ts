import type { Context } from './context';
import { prisma as sharedPrisma } from '@t212/shared';

// A variable of the file: what it is given is the file's own.
let prisma: Context['prisma'];
export function use(own: any) {
  prisma = own.db;
}
export async function isolated() {
  await prisma.note.deleteMany();
}
export async function shared() {
  return sharedPrisma.note.count();
}
