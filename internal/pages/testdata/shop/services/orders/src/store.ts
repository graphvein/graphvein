import { PrismaClient } from '@prisma/client';

const prisma = new PrismaClient();

export function listOrders() {
  return prisma.order.findMany();
}

export function findOrder(id: string) {
  return prisma.order.findUnique({ where: { id } });
}

export function addOrder(data: { customerId: string }) {
  return prisma.order.create({ data });
}
