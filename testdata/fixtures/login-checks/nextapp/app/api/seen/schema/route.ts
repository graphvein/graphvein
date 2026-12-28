import { parseRequest } from "@/lib/request";
import { z } from "zod";

export async function POST(request: Request) {
  const { auth, error } = await parseRequest(request, z.object({}));
  if (error) {
    return error();
  }
  return Response.json(auth);
}
