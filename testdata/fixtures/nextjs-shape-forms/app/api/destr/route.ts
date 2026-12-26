import { NextResponse } from 'next/server';
export function GET({ nextUrl }: any) { return NextResponse.json({ v: nextUrl.searchParams.get('s') }); }
