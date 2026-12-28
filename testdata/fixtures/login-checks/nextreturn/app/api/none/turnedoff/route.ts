import { sealedUser } from "@/lib/guard";

export async function GET(request: Request) {
  const { query, error } = await sealedUser(request, undefined, { open: true });
  if (error) return error();
  return Response.json(query);
}
