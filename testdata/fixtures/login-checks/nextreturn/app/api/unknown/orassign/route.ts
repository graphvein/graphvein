import { settings } from "@/lib/settings";

export async function GET(request: Request) {
  let allowed = !!request.headers.get("authorization");
  allowed ||= (await settings()).allowed;
  if (!allowed) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
