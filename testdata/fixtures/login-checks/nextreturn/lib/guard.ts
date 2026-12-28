import { NextResponse } from "next/server";
import { readSealed } from "@/lib/seal";

export class SignInError extends Error {
  constructor() {
    super("sign in first");
  }
}

function tokenOf(request: Request) {
  return request.headers.get("authorization");
}

export function requireUser(request: Request) {
  const token = tokenOf(request);
  if (!token) {
    return NextResponse.json({ error: "login" }, { status: 401 });
  }
  return { token };
}

export function requirePlain(request: Request) {
  if (!tokenOf(request)) {
    return Response.json({ error: "login" }, { status: 401 });
  }
  return { ok: true };
}

export async function checkUser(request: Request) {
  const token = tokenOf(request);
  if (!token) {
    return { ok: false as const, response: Response.json({ error: "login" }, { status: 403 }) };
  }
  return { ok: true as const, token };
}

export async function lookUser(request: Request) {
  const token = tokenOf(request);
  return token ? { user: token } : { error: "login", status: 401 };
}

export function deviceOf(request: Request) {
  return request.headers.get("x-api-key") ?? new Response("login", { status: 401 });
}

export function pairOf(request: Request): [string | null, Response | null] {
  const token = tokenOf(request);
  return token ? [token, null] : [null, new Response("login", { status: 401 })];
}

export function userOrThrow(request: Request) {
  const token = tokenOf(request);
  if (!token) {
    throw new SignInError();
  }
  return { token };
}

export async function validateUserAndToken(header: string | null | undefined) {
  if (!header) return {};
  const token = header.replace("Bearer ", "");
  const user = readSealed(token);
  if (!user) return {};
  return { user, token };
}

export async function sealedUser(request: Request, schema?: (query: any) => boolean, options?: { open: boolean }) {
  const query = Object.fromEntries(new URL(request.url).searchParams);
  let error: undefined | (() => Response);
  let auth = null;
  if (schema && !schema(query)) {
    error = () => Response.json({ error: "input" }, { status: 400 });
  }
  if (!options?.open && !error) {
    auth = readSealed(tokenOf(request)?.split(" ")[1]);
    if (!auth) {
      error = () => Response.json({ error: "login" }, { status: 401 });
    }
  }
  return { query, auth, error };
}

export async function guestOr(request: Request) {
  const token = tokenOf(request);
  return { ok: true, user: token ? { token } : { guest: true } };
}

export async function refusalOf(request: Request) {
  return tokenOf(request) ? { ok: false } : null;
}

export function allowGuests(state: { allowed: boolean }) {
  state.allowed = process.env.GUESTS !== "no";
}
