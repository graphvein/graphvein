import { allowGuests } from "@/lib/guard";

// The function changes the object it is given.
export async function GET(request: Request) {
  const state = { allowed: !!request.headers.get("authorization") };
  allowGuests(state);
  if (!state.allowed) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
