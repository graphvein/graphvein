export async function GET(request: Request) {
  const problems: string[] = [];
  if (!request.headers.get("authorization")) problems.push("login");
  if (problems.length > 0) {
    return Response.json({ problems }, { status: 401 });
  }
  return Response.json({});
}
