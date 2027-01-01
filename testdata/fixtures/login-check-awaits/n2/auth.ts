import NextAuth from "next-auth";
export const { auth, handlers, signIn } = NextAuth({ providers: [], secret: "x" });
