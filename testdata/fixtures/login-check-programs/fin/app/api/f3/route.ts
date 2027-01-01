import { cookies } from "next/headers";
async function who() { return (await cookies()).get("session")?.value ?? null; }
export async function GET() { if (!who()) return new Response('', { status: 401 }); return Response.json({ s: 1 }); }
