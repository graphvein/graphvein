import { NextResponse } from 'next/server';
export function GET({ url }: any) { return NextResponse.json({ v: url }); }
