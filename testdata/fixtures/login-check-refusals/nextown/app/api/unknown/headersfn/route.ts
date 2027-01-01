import { headers } from "next/headers";
import { reply } from "answers";
export async function GET() { await reply.check(await headers()); return Response.json([]); }
