import { settings } from "@/lib/settings";

export async function GET(request: Request) {
  let ways = request.headers.get("authorization") ? 1 : 0;
  if ((await settings()).allowed) ways++;
  if (ways === 0) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
