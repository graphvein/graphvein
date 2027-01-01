import { loadTenant, workspace, plan, ensure, mustUser, answer, deny, verify, who, mode, guard, guardOpen, guardMode, als, HttpError } from "@/lib/h"; import { store, problems } from "@/lib/outside"; import { cookies, headers } from "next/headers"; import { NextResponse } from "next/server";
export async function GET() { try { await verify(); } finally { return Response.json({ secret: 1 }); } }
