import { NextResponse } from 'next/server';
export function POST(req: Request) { return req.clone().json().then((b) => NextResponse.json({ v: b.s })); }
