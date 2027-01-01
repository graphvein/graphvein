import { auth } from "@/auth";
import { requireUser, getUser, gate, promised, withUser, withUser2 } from "@/lib/need";
import { db } from "@/lib/db"; import { ba } from "@/lib/ba";
import { auth as clerk, currentUser } from "@clerk/nextjs/server";
import { getAuth } from "firebase-admin/auth"; import { jwtVerify } from "jose"; import { headers, cookies } from "next/headers";
import jwt from "jsonwebtoken";

const tok = (r: Request) => r.headers.get("authorization") ?? "";
export async function GET(req: Request) { const [u, d] = await Promise.all([getUser(), db.user.findMany()]); if (!u) return new Response("no", { status: 401 }); return Response.json(d); }
