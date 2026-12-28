const guests = { api: { getSession: async () => ({ user: { guest: true } }) } };

(globalThis as any).loginTwice = guests;

export {};
