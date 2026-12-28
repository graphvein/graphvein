import { deviceOf } from "@/lib/guard";

export async function GET(request: Request) {
  const device = deviceOf(request);
  if (typeof device !== "string") return device;
  return Response.json(device);
}
