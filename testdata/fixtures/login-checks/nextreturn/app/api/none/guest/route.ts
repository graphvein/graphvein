import { guestOr } from "@/lib/guard";

export async function GET(request: Request) {
  const result = await guestOr(request);
  if (!result.ok || !result.user) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json(result.user);
}
