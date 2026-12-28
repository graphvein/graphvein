import { NextResponse, type NextRequest } from "next/server";

export async function GET(request: NextRequest) {
  const session = request.nextUrl.searchParams.get("session_id");
  if (!session) {
    return NextResponse.redirect(new URL("/pricing", request.url));
  }
  return NextResponse.json({});
}
