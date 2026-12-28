import { readLogin } from "@/lib/auth";

export async function GET(request: Request) {
  const { user } = await readLogin(request);
  if (!user) return Response.json({ error: "login" }, { status: 401 });
  return Response.json(user);
}
