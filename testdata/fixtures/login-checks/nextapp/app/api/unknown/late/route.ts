import { getServerSession } from "next-auth";
import { prisma } from "@/lib/prisma";

// The order is stored before anybody asks who sent it.
export async function POST(request: Request) {
  const body = await request.json();
  await prisma.order.create({ data: body });
  const session = await getServerSession();
  if (!session) {
    return new Response("login", { status: 401 });
  }
  return Response.json({});
}
