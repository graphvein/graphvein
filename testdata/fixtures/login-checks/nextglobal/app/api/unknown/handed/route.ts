import { handed } from "@/lib/auth";
import "@/lib/other";

export async function GET(request: Request) {
  const session = await handed.api.getSession({ headers: request.headers });
  if (!session) return Response.json({ error: "login" }, { status: 401 });
  return Response.json(session);
}
