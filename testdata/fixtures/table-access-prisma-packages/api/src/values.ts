import * as all from '@t212/shared';
import { caller, lazy, mirror, pending, prisma, service } from '@t212/shared';

export async function read() {
  return prisma.note.findMany();
}
// These hold a client or only have methods of the same names.
export async function calls() {
  await caller.user.create();
  await service.note.create({});
  await mirror.note.create();
  await lazy.note.create();
  await all.caller.user.create();
  await (pending as any).note.create();
}
export async function handed(caller: any) {
  await caller.user.create();
}
