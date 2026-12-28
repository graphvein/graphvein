// Supabase call oracle (ADR 0130, rows SB-R, SB-E and SB-S of
// docs/extract/supabase.md): runs each linked call of our own fixtures (never
// of another repository, since it evaluates the source text) with the real @supabase/supabase-js client, whose fetch
// records the request and answers without a network, and prints method,
// path, schema header and argument names.
//
//   node supabase_calls.cjs <dir with node_modules/@supabase/supabase-js> <calls.json>
//
// calls.json: [{"id", "receiver", "chain", "schema", "consts", "bound"}];
// chain is the source text of the call, starting with the receiver's text
// (`supabase`, `supabase.storage`, `supabase.functions`), which is replaced
// by the client's; consts and bound are as in postgrest_chains.cjs, given holds
// values of further names, absent lists names without one (undefined), and any
// other free name is a placeholder. Type arguments and casts are removed
// with Node's own type stripping.
'use strict';
const fs = require('fs');
const path = require('path');
const { stripTypeScriptTypes } = require('module');

const [dir, input] = process.argv.slice(2);
process.removeAllListeners('warning');
const { createClient } = require(path.join(dir, 'node_modules', '@supabase', 'supabase-js'));
const calls = JSON.parse(fs.readFileSync(input, 'utf8'));

function placeholder() {
  const p = new Proxy(function () {}, {
    get: (_, k) => {
      if (k === Symbol.toPrimitive || k === 'toString' || k === 'valueOf' || k === 'toJSON') return () => 'placeholder';
      if (k === 'then' || k === Symbol.iterator) return undefined;
      return p;
    },
    apply: () => p,
  });
  return p;
}

function replaceStart(text, name, by) {
  if (!text.startsWith(name) || /[\w$]/.test(text.charAt(name.length))) return null;
  return by + text.slice(name.length);
}

async function run(c) {
  const requests = [];
  const capture = async (url, init) => {
    const u = new URL(String(url && url.url ? url.url : url));
    const headers = new Headers(init && init.headers);
    let args = [...u.searchParams.keys()];
    let body = null;
    if (init && typeof init.body === 'string') {
      try { body = JSON.parse(init.body); args = Object.keys(body || {}); } catch { body = init.body; }
    }
    requests.push({ method: (init && init.method) || 'GET', path: decodeURIComponent(u.pathname), query: u.search, args, body, region: headers.get('x-region') || '',
      schema: headers.get('content-profile') || headers.get('accept-profile') || '' });
    return new Response('{}', { status: 200, headers: { 'content-type': 'application/json' } });
  };
  const options = { global: { fetch: capture }, auth: { persistSession: false, autoRefreshToken: false } };
  if (c.schema && c.schema !== 'public') options.db = { schema: c.schema };
  const client = createClient('http://oracle.invalid', 'key', options);
  let chain = c.chain.replace(/^await\s+/, '');
  if (c.bound) {
    chain = replaceStart(chain, c.bound.name, c.bound.text);
    if (chain === null) return { id: c.id, error: 'the call does not start with its const binding' };
  }
  const member = /\.\s*(storage|functions)$/.exec(c.receiver);
  chain = replaceStart(chain, c.receiver, member ? 'client.' + member[1] : 'client');
  if (chain === null) return { id: c.id, error: 'the call does not start with its receiver' };
  const scope = new Proxy({}, {
    has: (_, k) => typeof k === 'string' && k !== 'client' && !(k in globalThis),
    get: (_, k) => (k === Symbol.unscopables || (c.absent || []).includes(k) ? undefined : c.consts && Object.prototype.hasOwnProperty.call(c.consts, k) ? c.consts[k] : c.given && Object.prototype.hasOwnProperty.call(c.given, k) ? c.given[k] : placeholder()),
  });
  const body = stripTypeScriptTypes('async function call(client: any) { return (' + chain + '); }', { mode: 'transform' });
  // eslint-disable-next-line no-new-func
  const call = new Function('scope', 'with (scope) { ' + body + '; return call; }')(scope);
  let result;
  try { result = await call(client); } catch (err) { if (requests.length === 0) return { id: c.id, error: String((err && err.message) || err) }; }
  const url = result && result.data && result.data.publicUrl;
  return { id: c.id, requests, publicUrl: url ? decodeURIComponent(new URL(url).pathname) : '' };
}

(async () => {
  const out = [];
  for (const c of calls) out.push(await run(c));
  process.stdout.write(JSON.stringify(out, null, 1) + '\n');
})();
