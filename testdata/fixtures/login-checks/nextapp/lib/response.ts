export function unauthorized(error?: Record<string, any>) {
  return Response.json({ error: { message: "login", ...error } }, { status: 401 });
}
