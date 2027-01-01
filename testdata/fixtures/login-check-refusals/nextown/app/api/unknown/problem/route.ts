import { getServerSession } from "next-auth";
import { Problem } from "@/lib/answers";
export async function GET() { const s = await getServerSession({}); if (!s) return new Problem(401).toResponse(); return Response.json([]); }
