import { lookUser } from "@/lib/guard";

export async function GET(request: Request) {
  const result = await lookUser(request);
  if ("error" in result) {
    return Response.json({ error: result.error }, { status: result.status });
  }
  return Response.json(result.user);
}
