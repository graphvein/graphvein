import { NextResponse } from "next/server";
import { requirePlain } from "@/lib/guard";

// The helper gives a Response, which is no NextResponse.
export async function GET(request: Request) {
  const result = requirePlain(request);
  if (result instanceof NextResponse) return result;
  return Response.json({});
}
