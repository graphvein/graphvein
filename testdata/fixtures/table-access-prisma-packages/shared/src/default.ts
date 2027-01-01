import { PrismaClient } from '@prisma/client';
declare const global: { shared: PrismaClient };
if (!global.shared) global.shared = new PrismaClient();
export default global.shared;
