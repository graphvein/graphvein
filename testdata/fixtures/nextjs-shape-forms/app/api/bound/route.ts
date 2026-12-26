import { NextResponse } from 'next/server';
export function POST(req: Request) { const j = req.json.bind(req); return j().then((b: any) => NextResponse.json(b)); }
