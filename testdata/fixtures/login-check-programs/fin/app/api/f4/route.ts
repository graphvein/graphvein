import { cookies } from "next/headers";
async function who() { return (await cookies()).get("session")?.value ?? null; }
import { cookies as c } from 'next/headers';
export async function GET() { const u = cookies().get('session'); if (!u) return new Response('', { status: 401 }); return Response.json({ s: 1 }); }
