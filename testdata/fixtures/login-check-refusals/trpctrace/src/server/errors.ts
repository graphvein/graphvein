import { TRPCError } from "@trpc/server";

const text = "Sign in first.";
export const signIn = () => new TRPCError({ code: "UNAUTHORIZED", message: text });
