export class Problem { constructor(code) { this.code = code; } send(res) { res.writeHead(this.code); res.end(); } }
export const deny = (res) => res.sendStatus(401);
export const table = { deny: (res) => res.sendStatus(401) };
