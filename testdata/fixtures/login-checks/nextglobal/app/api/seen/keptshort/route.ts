import { short } from "@/lib/auth";

export async function GET(request: Request) {
  const session = await short.api.getSession({ headers: request.headers });
  if (!session) return Response.json({ error: "login" }, { status: 401 });
  return Response.json(session);
}
