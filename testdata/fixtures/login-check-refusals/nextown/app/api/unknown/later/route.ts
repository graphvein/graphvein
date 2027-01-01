import { getServerSession } from "next-auth";
import { reply } from "answers";
export async function GET() { const s = await getServerSession({}); let out; if (!s) { out = reply.no(); } else { out = Response.json([]); } return out; }
