export function POST(req: any) { return req.bytes().then((b: any) => new Response(b)); }
