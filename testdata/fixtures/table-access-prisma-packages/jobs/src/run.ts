import { prisma } from '@t212/shared';
import { billing } from '@t212/billing';

export async function both() {
  await prisma.note.deleteMany();
  await billing.invoice.deleteMany();
}
// Two clients reach this package: which one is handed on is not known.
export async function either(ctx: any) {
  await ctx.prisma.note.deleteMany();
}
