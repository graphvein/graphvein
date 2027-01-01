import { cookies, headers } from "next/headers";
import { AsyncLocalStorage } from "node:async_hooks";
import { store } from "./outside";
export class HttpError extends Error { constructor(public status: number) { super(); } }
export async function loadTenant() { const c = await cookies(); const v = c.get("session"); if (!v) throw new HttpError(401); return v.value; }
async function inner() { const v = (await cookies()).get("session")?.value; if (!v) throw new HttpError(401); return v; }
export async function workspace(id: string) { const label = id.trim(); const v = await inner(); if (!label) throw new HttpError(400); return { v, label }; }
export async function plan(id: string) { const p = await store.plan(id); if (!p) throw new HttpError(401); return p; }
export async function ensure(id: string) { const n = await store.count(id); if (n > 3) { return Response.json({ e: "limit" }, { status: 401 }); } return null; }
export const als = new AsyncLocalStorage<any>();
export function mustUser() { const u = als.getStore(); if (!u) throw new HttpError(401); return u; }
export function answer(status: number) { const b = { status }; return Response.json(b, { status }); }
export function deny() { const b = { e: 1 }; return Response.json(b, { status: 401 }); }
export async function verify() { const v = (await cookies()).get("session"); if (!v) throw new HttpError(401); }
export async function who() { const v = (await cookies()).get("session")?.value; return v ?? null; }
export const mode = () => { if (process.env.A) return "a"; if (process.env.B) return "b"; if (process.env.C) return "c"; if (process.env.D) return ""; return "strict"; };
export function guard(h: any) { return async (req: Request) => { try { await verify(); } catch (e) { return deny(); } return h(req); }; }
export function guardOpen(h: any) { return async (req: Request) => { try { await verify(); } catch (e) { console.error(e); } return h(req); }; }
export function guardMode(h: any) { return async (req: Request) => { if (!mode()) return h(req); await verify(); return h(req); }; }
