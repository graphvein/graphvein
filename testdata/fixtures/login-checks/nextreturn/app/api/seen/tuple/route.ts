import { pairOf } from "@/lib/guard";

export async function GET(request: Request) {
  const [user, refusal] = pairOf(request);
  if (refusal) return refusal;
  return Response.json(user);
}
