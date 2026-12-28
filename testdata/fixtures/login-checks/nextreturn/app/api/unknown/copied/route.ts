import { settings } from "@/lib/settings";

export async function GET(request: Request) {
  const state = { allowed: !!request.headers.get("authorization") };
  Object.assign(state, await settings());
  if (!state.allowed) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
