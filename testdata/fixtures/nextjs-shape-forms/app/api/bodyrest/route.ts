import { NextResponse } from 'next/server';
import * as u from '../../../lib/u';
export function POST(req: Request) { return u.bodyRest(req).then((s) => NextResponse.json({ v: s })); }
