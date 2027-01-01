import type { prisma } from '@t212/shared';
export type Context = { prisma: typeof prisma; tx: typeof prisma; caller: any };
