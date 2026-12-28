import { NextResponse } from "next/server";
import { requireUser } from "@/lib/guard";

export async function GET(request: Request) {
  const user = requireUser(request);
  if (user instanceof NextResponse) return user;
  return Response.json(user);
}
