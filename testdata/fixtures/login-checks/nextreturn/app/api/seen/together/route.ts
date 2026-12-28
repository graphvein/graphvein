import { checkUser } from "@/lib/guard";

export async function GET(request: Request) {
  const [result, text] = await Promise.all([checkUser(request), request.text()]);
  if (!result.ok) return result.response;
  return Response.json(text);
}
