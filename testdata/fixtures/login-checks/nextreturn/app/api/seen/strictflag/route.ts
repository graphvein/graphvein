import { checkUser } from "@/lib/guard";

export async function GET(request: Request) {
  const result = await checkUser(request);
  if (result.ok === false) return result.response;
  return Response.json(result.token);
}
