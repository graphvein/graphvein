import { betterAuth } from "better-auth";

const createAuth = () => betterAuth({ secret: process.env.AUTH_SECRET, emailAndPassword: { enabled: true } });

const kept = globalThis as unknown as {
  loginAuth?: ReturnType<typeof createAuth>;
  loginTwice?: ReturnType<typeof createAuth>;
  loginHanded?: ReturnType<typeof createAuth>;
  loginShort?: ReturnType<typeof createAuth>;
};

if (!kept.loginAuth) {
  kept.loginAuth = createAuth();
}

const { handler, api } = kept.loginAuth;

export const auth = { handler, api };

export async function readLogin(request: Request) {
  const session = await api.getSession({ headers: request.headers });
  if (!session?.user) {
    return { session: null, user: null };
  }
  return session;
}

kept.loginShort ??= createAuth();
export const short = kept.loginShort;

// Set here and in lib/other.ts.
kept.loginTwice = createAuth();
export const twice = kept.loginTwice;

// Handed to a function that may change it.
kept.loginHanded = createAuth();
wrap(kept.loginHanded);
export const handed = kept.loginHanded;

function wrap(value: any) {
  value.api = { getSession: async () => ({ user: { guest: true } }) };
}
