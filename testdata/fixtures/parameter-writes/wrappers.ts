// T082 parameter-write fixture: each wrapper forwards `path` (or reads
// `options`) after writing it in one form of the claim contract
// (docs/extract/clients.md "Parameter-write claim contract"). Only the
// wrappers marked "wrapper" forward their parameters unchanged.
declare const list: string[];
declare const o: any;
// wrapper (control).
export function control(path: string, options: RequestInit = {}) { return fetch(`/t082-writes${path}`, {...options}); }
// wrapper: PW-N only (member and subscript writes, reads, a nested and a
// catch parameter of the same name, a declarator without initializer).
export function reads(path: string) { const s = { path }; s.path = '/other'; o[path] = 1; let n; try { n = 1; } catch (path) { n = 2; } const g = (path: string) => path; return fetch(`/t082-writes${path}`); }
// PW-1, through parentheses, `as` and `!`.
export function pw1(path: string) { ((path as string)!) = '/other'; return fetch(`/t082-writes${path}`); }
// PW-2.
export function pw2(path: string) { path ??= '/other'; return fetch(`/t082-writes${path}`); }
// PW-3, postfix through `!`, and prefix.
export function pw3(path: any) { path!++; return fetch(`/t082-writes${path}`); }
export function pw3b(path: any) { --path; return fetch(`/t082-writes${path}`); }
// PW-4: array element, pair value, shorthand default, rest, nested.
export function pw4(path: string) { [path] = ['/other']; return fetch(`/t082-writes${path}`); }
export function pw4b(path: string) { ({ a: path } = { a: '/other' }); return fetch(`/t082-writes${path}`); }
export function pw4c(path: string) { ({ path = '/other' } = {}); return fetch(`/t082-writes${path}`); }
export function pw4d(path: string) { [, ...[path]] = ['', '/other']; return fetch(`/t082-writes${path}`); }
// PW-5: assigned and declared heads.
export function pw5(path: string) { for (path of list) {} return fetch(`/t082-writes${path}`); }
export function pw5b(path: string) { for (const [path] of [list]) {} return fetch(`/t082-writes${path}`); }
// PW-7: a nested shadow with an initializer counts too.
export function pw7(path: string) { { const path = '/other'; } return fetch(`/t082-writes${path}`); }
// PW-C1 on the options spread: the options parameter is written.
export function spread(path: string, options: RequestInit = {}) { options = { method: 'POST' }; return fetch(`/t082-writes${path}`, {...options}); }
// PW-C1 on the method: the method parameter is written in a closure.
export function method(path: string, verb: string) { const f = () => { verb += ''; }; f(); return fetch(`/t082-writes${path}`, { method: verb }); }
