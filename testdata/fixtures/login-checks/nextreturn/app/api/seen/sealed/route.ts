import { sealedUser } from "@/lib/guard";

// A request with a wrong query gets 400 before the login is looked at. It does
// not reach the route's work either.
export async function GET(request: Request) {
  const { auth, error } = await sealedUser(request, (query) => query.bad === undefined);
  if (error) return error();
  return Response.json(auth);
}
