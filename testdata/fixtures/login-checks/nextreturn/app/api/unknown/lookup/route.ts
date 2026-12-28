import { userOf } from "@/lib/settings";

// Whether nobody is a user is decided by code that is not read.
export async function GET(request: Request) {
  const user = await userOf(request.headers.get("authorization"));
  if (!user) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json(user);
}
