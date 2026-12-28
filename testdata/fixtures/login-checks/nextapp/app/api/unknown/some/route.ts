import { getServerSession } from "next-auth";

export async function GET(request: Request) {
  const chat = await fetch("https://example.com/chat").then((r) => r.json());
  if (chat.private) {
    const session = await getServerSession();
    if (!session) {
      return new Response("login", { status: 401 });
    }
  }
  return Response.json(chat);
}
