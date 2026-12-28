import { checkUser } from "@/lib/guard";

// The refusal is there and nobody returns it.
export async function GET(request: Request) {
  const result = await checkUser(request);
  if (!result.ok) console.warn("no login");
  return Response.json({});
}
