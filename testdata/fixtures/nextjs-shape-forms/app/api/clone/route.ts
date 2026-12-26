import { NextResponse } from 'next/server';
export function GET(req: any) { const n = req.nextUrl.clone(); return NextResponse.json({ v: n.search }); }
