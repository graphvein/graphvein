import { auth } from "../auth";
import { redirect } from "next/navigation";
export async function requireUser() { const s = await auth(); if (!s) throw new Response("no", { status: 401 }); return s.user; }
export async function getUser() { const s = await auth(); return s?.user ?? null; }
export async function gate() { const s = await auth(); if (!s) redirect("/login"); }
export const promised = () => requireUser();
export function withUser(h: (u: any) => Promise<Response>) { return async (req: Request) => { const u = getUser(); if (!u) return new Response("no", { status: 401 }); return h(u); }; }
export function withUser2(h: (u: any) => Promise<Response>) { return async (req: Request) => { const u = await getUser(); if (!u) return new Response("no", { status: 401 }); return h(u); }; }
