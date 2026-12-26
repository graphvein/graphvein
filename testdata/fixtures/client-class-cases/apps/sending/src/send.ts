const BASE = '/v2';
export const send = (path: string) => fetch(BASE + path).then((r) => r.json());
