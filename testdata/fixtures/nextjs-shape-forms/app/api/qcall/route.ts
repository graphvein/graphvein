import { NextResponse } from 'next/server';
import { q } from '../../../lib/u';
export function GET(req: Request) { return NextResponse.json({ v: await_(q(req)) }); }
const await_ = (x: any) => x;
