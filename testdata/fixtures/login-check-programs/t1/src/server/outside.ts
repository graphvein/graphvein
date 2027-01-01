import { PrismaClient } from "@prisma/client";
export const db: any = new PrismaClient(); export const limiter: any = (globalThis as any).limiter; export const plans: any = (globalThis as any).plans;
