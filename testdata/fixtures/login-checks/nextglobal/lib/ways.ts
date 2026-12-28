import { betterAuth } from "better-auth";
import { origin } from "@/lib/origin";

// Its options have a condition: there are several ways to the same object.
const createAuth = () => betterAuth({ baseURL: origin(process.env.PUBLIC_URL), emailAndPassword: { enabled: true } });

const kept = globalThis as unknown as { loginWays?: ReturnType<typeof createAuth> };
if (!kept.loginWays) kept.loginWays = createAuth();
export const ways = kept.loginWays;
