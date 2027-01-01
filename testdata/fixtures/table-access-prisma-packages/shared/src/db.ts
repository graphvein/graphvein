import { PrismaClient } from '@prisma/client';
import { createClient } from './make';
import { remember } from './remember';
import { Service, createCaller, createHttpMirror, createLazy } from './service';

class Clients {
  private static one: PrismaClient;
  static get() {
    Clients.one ??= new PrismaClient();
    return Clients.one;
  }
}
declare const globalThis: { db: PrismaClient | undefined };
export const prisma = globalThis.db ?? Clients.get();
export function closed() { return { note: { count: () => 0 } }; }

// Made in another file of the package, behind a callback, or from a client.
export const report = remember('report', () => {
  const client = createClient();
  return client;
});
export const replica = process.env.REPLICA ? prisma.$extends({ name: 'replica' }) : prisma;
export let late: PrismaClient;
if (process.env.LATE) late = new PrismaClient();
export { prisma as same };

// No clients: each only gets one.
export const caller = createCaller({ prisma });
export const service = new Service(prisma);
export const mirror = createHttpMirror('https://example.com');
export const lazy = createLazy(() => prisma);
export const box = { prisma };
export const pending = connect();
async function connect() { return new PrismaClient(); }
