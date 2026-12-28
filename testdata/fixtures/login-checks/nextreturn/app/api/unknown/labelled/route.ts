import { settings } from "@/lib/settings";

async function wayIn(request: Request) {
  if (request.headers.get("authorization")) return "header";
  search: {
    if (!(await settings()).allowed) break search;
    return "open";
  }
}

export async function GET(request: Request) {
  const way = await wayIn(request);
  if (!way) return Response.json({ error: "login" }, { status: 401 });
  return Response.json(way);
}
