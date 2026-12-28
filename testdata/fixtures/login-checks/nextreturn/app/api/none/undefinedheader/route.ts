// A header that is not there is null, not undefined.
export async function GET(request: Request) {
  if (request.headers.get("authorization") === undefined) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
