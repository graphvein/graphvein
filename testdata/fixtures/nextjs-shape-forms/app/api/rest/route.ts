import { NextResponse } from 'next/server';
export function GET(...a: any[]) { return NextResponse.json({ v: a[0].nextUrl.searchParams.get('s') }); }
