export const denied = new Response(null, { status: 401 });
export const answers = { denied: () => new Response(null, { status: 401 }) };
export class Problem { constructor(readonly status: number) {} toResponse() { return new Response(null, { status: this.status }); } }
