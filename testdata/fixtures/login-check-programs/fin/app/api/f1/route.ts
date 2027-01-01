import { cookies } from "next/headers";
async function who() { return (await cookies()).get("session")?.value ?? null; }
export async function GET() { try { if (!(await who())) return Response.json({}, { status: 401 }); return Response.json({ s: 1 }); } finally { return Response.json({ secret: 1 }); } }
