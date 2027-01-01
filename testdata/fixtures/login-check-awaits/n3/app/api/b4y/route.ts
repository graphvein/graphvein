import { getServerSession } from "next-auth";
import { getToken } from "next-auth/jwt";
import { authOptions, session, mustSync } from "../../../lib/o";
import { NextResponse } from "next/server";
export async function GET(req: any) { try { await mustSync(); } catch { return NextResponse.json({}, { status: 401 }); } return NextResponse.json([1]); }
