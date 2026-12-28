import { loadItems } from "@/lib/data/profile";

export async function GET() {
  return Response.json(await loadItems());
}
