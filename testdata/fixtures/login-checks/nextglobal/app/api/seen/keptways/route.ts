import { ways } from "@/lib/ways";

export async function GET(request: Request) {
  const session = await ways.api.getSession({ headers: request.headers });
  if (!session) return Response.json({ error: "login" }, { status: 401 });
  return Response.json(session);
}
