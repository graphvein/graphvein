import type { Context } from './context';

export async function context(ctx: Context) {
  return ctx.prisma.note.findMany();
}
export async function parameter(prisma: Context['prisma']) {
  return prisma.user.findMany();
}
export async function unpacked({ prisma }: Context) {
  return prisma.user.count();
}
export async function transaction(tx: Context['tx']) {
  await tx.note.deleteMany();
}
export async function transactionMember(params: Context) {
  await params.tx.note.create({ data: {} as never });
}
export async function handedTransaction(ctx: Context) {
  await ctx.prisma.$transaction(async (client) => {
    await client.user.deleteMany();
  });
}
