import { sealedUser } from "@/lib/guard";

export async function GET(request: Request) {
  let error, auth;
  ({ auth, error } = await sealedUser(request));
  if (error) return error();
  return Response.json(auth);
}
