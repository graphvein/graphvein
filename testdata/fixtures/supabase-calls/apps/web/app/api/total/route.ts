import { load } from "../../../lib/load";

export async function GET() {
  const { data } = await load();
  return Response.json({ total: data });
}
