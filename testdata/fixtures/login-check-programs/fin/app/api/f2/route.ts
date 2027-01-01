import { cookies } from "next/headers";
async function who() { return (await cookies()).get("session")?.value ?? null; }
export async function GET() { const u = who(); if (!u) return Response.json({}, { status: 401 }); return Response.json({ s: 1 }); }
