import { SignInError, userOrThrow } from "@/lib/guard";

export async function GET(request: Request) {
  try {
    return Response.json(userOrThrow(request));
  } catch (error) {
    if (error instanceof SignInError) {
      return Response.json({ error: "login" }, { status: 401 });
    }
    return Response.json({ error: "failed" }, { status: 500 });
  }
}
