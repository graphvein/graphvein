import { parseRequest } from "@/lib/request";

export async function GET(request: Request) {
  const { auth, error } = await parseRequest(request);
  if (error) {
    return error();
  }
  return Response.json(auth);
}
