import { NextResponse } from 'next/server';
export function GET() { return NextResponse.json({ v: arguments[0].nextUrl.search }); }
