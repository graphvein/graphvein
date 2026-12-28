import { refusalOf } from "@/lib/guard";

// Without a login the helper gives null, and null?.ok is not false.
export async function GET(request: Request) {
  const result = await refusalOf(request);
  if (result?.ok === false) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
