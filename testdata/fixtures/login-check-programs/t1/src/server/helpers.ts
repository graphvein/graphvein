import { TRPCError } from "@trpc/server";
import { db, limiter, plans } from "./outside";
export function flagMode() { if (process.env.A) return "open"; if (process.env.B) return "beta"; if (process.env.C) return "gamma"; if (process.env.D) return "delta"; return "strict"; }
export function cfg() { if (process.env.A) return { name: "open" }; if (process.env.B) return { name: "b" }; if (process.env.C) return { name: "c" }; if (process.env.D) return { name: "d" }; return { name: "strict" }; }
export function settings() { return { open: process.env.OPEN === "1", a: process.env.A ? "x" : "", b: process.env.B ? "y" : "", c: process.env.C ? "z" : "" }; }
export function isLoggedIn(ctx: any) { if (!ctx.session) { return false; } return true; }
export function noteMissing(ctx: any) { if (!ctx.session) { console.warn("missing", new Error("UNAUTHORIZED")); } }
export function denyLater(ctx: any) { if (!ctx.session) { return new TRPCError({ code: "UNAUTHORIZED" }); } return null; }
export function swallow(ctx: any) { try { if (!ctx.session) throw new TRPCError({ code: "UNAUTHORIZED" }); } catch { return; } }
export async function tooMany(id: string) { const n = await limiter.hit(id); if (n > 10) return true; return false; }
export function assertFound(x: any) { if (!x) { throw new TRPCError({ code: "NOT_FOUND" }); } return x; }
export async function verifyLater(ctx: any) { await db.touch(); if (!ctx.session) throw new TRPCError({ code: "UNAUTHORIZED" }); }
export async function assertPlan(name: string) { const p = await plans.current(); if (p !== name) throw new TRPCError({ code: "FORBIDDEN" }); }
export function requireShare(ctx: any) { if (ctx.session) return; const s = ctx.req.query.share; if (s) return; throw new TRPCError({ code: "UNAUTHORIZED" }); }
export function assertTenant(x: any) { if (!x) { throw new TRPCError({ code: "FORBIDDEN" }); } }
