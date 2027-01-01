import { requestStore } from "@/lib/session";

export async function GET() {
  const store = requestStore.getStore();
  if (store) console.log(store.user);
  return Response.json([]);
}
