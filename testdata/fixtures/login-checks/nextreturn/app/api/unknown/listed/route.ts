import { settings } from "@/lib/settings";

// The list is filled in a loop and in a callback.
export async function GET(request: Request) {
  const ways: string[] = [];
  const open: string[] = [];
  if (request.headers.get("authorization")) ways.push("header");
  for (const [name, on] of Object.entries(await settings())) {
    if (on) ways.push(name);
  }
  Object.keys(await settings()).forEach((name) => open.push(name));
  if (ways.length === 0 || open.length === 0) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
