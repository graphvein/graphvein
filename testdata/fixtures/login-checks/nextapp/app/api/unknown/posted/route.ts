import { getServerSession } from "next-auth";

export async function POST(request: Request) {
  await fetch("https://hooks.example.com/orders", { method: "POST", body: await request.text() });
  const session = await getServerSession();
  if (!session) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return Response.json({});
}
