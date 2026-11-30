// Row CP-8 (T093): importer.ts writes a member through a namespace import,
// which may write any export of this module.
export const NS = { a: '/t081-items' };
export function urlReadNamespace() { return fetch(NS.a); }
export const OTHER = { a: '/t081-items' };
export function urlReadOther() { return fetch(OTHER.a); }
