import { NextResponse } from 'next/server';
export function GET(req: Request) { return NextResponse.json({ v: req.url.split('?')[1] }); }
