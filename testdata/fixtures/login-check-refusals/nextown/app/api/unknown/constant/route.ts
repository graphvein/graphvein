import { getServerSession } from "next-auth";
import { denied } from "@/lib/answers";
export async function GET() { const s = await getServerSession({}); if (!s) return denied; return Response.json([]); }
