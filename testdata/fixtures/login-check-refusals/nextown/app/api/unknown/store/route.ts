import { HttpError, requestStore } from "@/lib/session";

export async function GET() {
  const store = requestStore.getStore();
  if (!store) throw new HttpError(401);
  return Response.json([]);
}
