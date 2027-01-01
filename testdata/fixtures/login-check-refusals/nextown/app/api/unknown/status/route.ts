import { getServerSession } from "next-auth";
import { reply } from "answers";
export async function GET() { const s = await getServerSession({}); if (!s) return Response.json([], { status: reply.code }); return Response.json([]); }
