import { NextResponse } from 'next/server';
export function GET(req: any) { return NextResponse.json({ v: req.nextUrl.searchParams.get('s') }); }
