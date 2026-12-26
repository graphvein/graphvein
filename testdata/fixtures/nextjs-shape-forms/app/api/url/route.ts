import { NextResponse } from 'next/server';
export function GET(req: Request) { return NextResponse.json({ v: new URL(req.url).searchParams.get('s') }); }
