import { NextResponse } from 'next/server';
export function GET(req: Request) { const { url } = req; return NextResponse.json({ v: url }); }
