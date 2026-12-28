// String(null) is the text "null".
export async function GET(request: Request) {
  const token = String(request.headers.get("authorization"));
  if (token.length === 0) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
