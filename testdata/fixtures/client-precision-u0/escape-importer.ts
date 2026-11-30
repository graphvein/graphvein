// Row CP-8 (T094): an importer passes an imported object to a call,
// aliases a member that is then written, calls a method of a member.
import { PASSED, ALIASED, PLAIN, RECEIVER, PRIM } from './shared';
import * as shared from './shared';
function register(t: { u: string }) { t.u = '/t081-url/a'; }
register(PASSED);
const a = ALIASED.inner;
a.u = '/t081-url/a';
console.log(PLAIN.u, PLAIN.inner);
const kept = PLAIN.inner;
console.log(kept.u);
PLAIN.u.toUpperCase();
RECEIVER.inner.set('/t081-url/a');
register(shared.VIA_NS);
console.log(PRIM);
