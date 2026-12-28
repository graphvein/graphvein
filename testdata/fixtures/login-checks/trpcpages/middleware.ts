import { NextResponse, type NextRequest } from "next/server";

// Only pages: the API is left out.
export function middleware(request: NextRequest) {
  if (!request.cookies.get("session")) {
    return NextResponse.redirect(new URL("/login", request.url));
  }
  return NextResponse.next();
}

export const config = { matcher: ["/((?!api|_next/static).*)"] };
