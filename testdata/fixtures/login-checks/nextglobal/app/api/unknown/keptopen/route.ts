import { readLogin } from "@/lib/auth";

// It asks for no login, unless the object in the global variable does.
export async function GET(request: Request) {
  const { user } = await readLogin(request);
  return Response.json({ name: user ? "you" : "nobody" });
}
