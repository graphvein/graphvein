import { PrismaClient } from '@prisma/client';
export const createClient = () => new PrismaClient();
