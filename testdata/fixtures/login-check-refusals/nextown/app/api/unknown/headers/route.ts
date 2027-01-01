import { reply } from "answers";
export async function GET(request: Request) { await reply.check(request.headers); return Response.json([]); }
