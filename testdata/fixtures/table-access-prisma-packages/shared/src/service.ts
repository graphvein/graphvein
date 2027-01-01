export const createCaller = (ctx: any): any => ({ user: { create: async () => ctx } });
export const createHttpMirror = (url: string): any => ({ note: { create: () => fetch(url) } });
export const createLazy = (get: () => any): any => ({ note: { create: async () => get } });
export class Service {
  constructor(private db: any) {}
  note = { create: async (_: any) => this.db };
}
