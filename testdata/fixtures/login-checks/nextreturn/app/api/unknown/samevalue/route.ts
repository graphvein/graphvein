// Two names for one object.
export async function GET(request: Request) {
  const state = { allowed: !!request.headers.get("authorization") };
  const other = state;
  other.allowed = process.env.GUESTS !== "no";
  if (!state.allowed) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
