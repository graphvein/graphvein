import { getServerSession } from "next-auth";
import { answers } from "@/lib/answers";
export async function GET() { const s = await getServerSession({}); if (!s) return answers["denied"](); return Response.json([]); }
