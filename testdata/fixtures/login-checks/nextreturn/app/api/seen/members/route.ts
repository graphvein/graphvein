import { validateUserAndToken } from "@/lib/guard";

export async function GET(request: Request) {
  const { user, token } = await validateUserAndToken(request.headers.get("authorization"));
  if (!user || !token) {
    return Response.json({ error: "login" }, { status: 403 });
  }
  return Response.json(user);
}
