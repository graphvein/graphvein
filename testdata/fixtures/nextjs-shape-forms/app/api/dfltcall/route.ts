import { NextResponse } from 'next/server';
import * as u from '../../../lib/u';
export function GET(req: any) { return NextResponse.json({ v: u.viaDflt(req) }); }
