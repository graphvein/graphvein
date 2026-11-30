// Rows FI-1 and FI-3: refused module-level init identifiers.
import { SHARED_INIT } from './shared';
let LET_INIT = { method: 'POST' };
const PAIR_A = { method: 'POST' }, PAIR_B = { method: 'PUT' };
export const EXPORTED = { method: 'POST' };
const LISTED = { method: 'POST' };
export { LISTED };
const WRITTEN = { method: 'POST' };
WRITTEN.method = 'PUT';
const ASSIGNED = { method: 'POST' };
Object.assign(ASSIGNED, { method: 'DELETE' });
const PASSED = { method: 'POST' };
const ALIASED = { method: 'POST' };
const alias = ALIASED;
const CLOSURE = { method: 'POST' };
const flag = process.env.T085_FLAG === '1';
const CONDITIONAL = flag ? { method: 'POST' } : { method: 'PUT' };
const PROTO = { __proto__: { method: 'PUT' } };
const FLIP = { method: 'POST', flip() { this.method = 'DELETE'; } };
const ARROW = { method: 'POST', log: () => 1 };
const GETTER = { get method() { return 'PUT'; } };
const BODY_GET = { body: 'x' };
const BODY_HEAD = { method: 'HEAD', body: 'x' };
const HAS_BODY = { body: 'x' };
const BODY_SPREAD = { ...HAS_BODY };
export function imported() { return fetch('/t085-items', SHARED_INIT); }
export function letInit() { return fetch('/t085-items', LET_INIT); }
export function pairA() { return fetch('/t085-items', PAIR_A); }
export function pairB() { return fetch('/t085-items', PAIR_B); }
export function exported() { return fetch('/t085-items', EXPORTED); }
export function listed() { return fetch('/t085-items', LISTED); }
export function written() { return fetch('/t085-items', WRITTEN); }
export function assigned() { return fetch('/t085-items', ASSIGNED); }
export function passed(prepare: (x: object) => void) { prepare(PASSED); return fetch('/t085-items', PASSED); }
export function aliased() { alias.method = 'DELETE'; return fetch('/t085-items', ALIASED); }
export function closure() { const r = fetch('/t085-items', CLOSURE); setTimeout(() => { CLOSURE.method = 'PUT'; }); return r; }
export function conditional() { return fetch('/t085-items', CONDITIONAL); }
export function proto() { return fetch('/t085-items', PROTO); }
export function flip() { return fetch('/t085-items', FLIP); }
export function arrow() { return fetch('/t085-items', ARROW); }
export function getter() { return fetch('/t085-items', GETTER); }
export function bodyGet() { return fetch('/t085-items', BODY_GET); }
export function bodyHead() { return fetch('/t085-items', BODY_HEAD); }
export function bodySpread() { return fetch('/t085-items', BODY_SPREAD); }
