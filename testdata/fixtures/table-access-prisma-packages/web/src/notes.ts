import { prisma } from '@t212/shared';
import * as shared from '@t212/shared';

export async function imported(id: string) {
  await prisma.note.delete({ where: { id } });
}
export async function relation(id: string) {
  return prisma.user.findUnique({ where: { id }, include: { notes: true } });
}
export async function raw() {
  return prisma.$queryRaw`SELECT id FROM "Note"`;
}
export async function namespace() {
  return shared.prisma.note.count();
}
export async function alias() {
  const db = prisma;
  return db.note.findMany();
}
export async function inTransaction(id: string) {
  await prisma.$transaction(async (tx) => {
    await tx.note.update({ where: { id }, data: { text: '' } });
  });
}
