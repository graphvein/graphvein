import { settings } from "@/lib/settings";

export async function GET(request: Request) {
  let allowed = !!request.headers.get("authorization");
  if (!allowed) {
    ({ allowed } = await settings());
  }
  if (!allowed) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
