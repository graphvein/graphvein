// T082 row PW-10: a file tree-sitter recovers from invalid syntax.
export function recovered(path: string) { return fetch(`/t082-writes${path}`); }
export const r1 = () => recovered('/item');
const broken = ;
