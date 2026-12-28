import { NextResponse, type NextRequest } from "next/server";

// The answer that lets a request on is made before the login is looked at.
export async function middleware(request: NextRequest) {
  const response = NextResponse.next();
  response.headers.set("x-frame-options", "DENY");
  if (!request.cookies.get("session")) {
    return NextResponse.json({ error: "login" }, { status: 401 });
  }
  return response;
}
