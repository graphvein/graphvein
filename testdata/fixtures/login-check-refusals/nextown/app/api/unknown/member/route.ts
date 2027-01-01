import { HttpError } from "@/lib/session";
import { teams } from "@/lib/teams";

// What the package answers may hang on a login.
export async function GET() {
  const team = await teams.current();
  if (!team) throw new HttpError(403);
  return Response.json([]);
}
