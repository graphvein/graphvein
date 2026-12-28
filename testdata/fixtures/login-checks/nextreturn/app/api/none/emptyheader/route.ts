export async function GET(request: Request) {
  if (request.headers.get("authorization") === "") {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
