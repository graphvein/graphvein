import { parseRequest } from "@/lib/request";

export async function GET(request: Request) {
  const { query, error } = await parseRequest(request, null, { skipAuth: true });
  if (error) {
    return error();
  }
  return Response.json(query);
}
