import axios from 'axios';

type Init = { method?: string };
type Options = { path: string; body?: string; method?: string; init?: Init };

// HP-U: what a constant pattern binds is written, by its name or another one.
const restWritten = async (o: Options) => { const { path, ...more } = o; more.method = 'PUT'; return fetch(`/api${path}`, more); };
const restAssigned = async (o: Options) => { const { path, ...more } = o; Object.assign(more, { method: 'PUT' }); return fetch(`/api${path}`, more); };
const restMaybe = async (o: Options) => { const { path, body, ...more } = o; if (!body) more.method = 'PUT'; return fetch(`/api${path}`, more); };
const turn = (init: Init) => { init.method = 'PUT'; };
const restGiven = async (o: Options) => { const { path, ...more } = o; turn(more); return fetch(`/api${path}`, more); };
const restNamed = async (o: Options) => { const { path, ...more } = o; const m = more; m.method = 'PUT'; return fetch(`/api${path}`, more); };
const restPath = async (o: Options) => { const { body, ...more } = o; more.path = '/orders'; return fetch(`/api${more.path}`, { method: 'POST', body }); };
const defaulted = async (o: Options) => { const { path, init = { method: 'POST' } } = o; init.method = 'PUT'; return fetch(`/api${path}`, init); };
// HP-1: nothing writes them.
const restKept = async (o: Options) => { const { path, body, ...more } = o; return fetch(`/api${path}`, { ...more, body }); };
const defaultKept = async (o: Options) => { const { path, init = { method: 'POST' } } = o; return fetch(`/api${path}`, init); };

// HP-U: a `var` belongs to the function around its block.
const hoisted = async (o: Options) => {
  if (o.path) { var c = o; }
  c!.method = 'PUT';
  return fetch(`/api${o.path}`, o);
};

// HP-U: the name of the function is given another one.
async function assigned(o: Options) { return fetch(o.path); }
const first = assigned;
// @ts-expect-error TypeScript refuses this write, JavaScript does not
assigned = async (o: Options) => first({ path: `/api${o.path}` });
// HP-1: another name `kept` is written, not the function's.
async function kept(o: Options) { return fetch(o.path); }
const other = () => { let kept = 1; kept = 2; return kept; };

// KC-6: the base address that create() got is replaced.
const moved = axios.create({ baseURL: '/api' });
moved.defaults.baseURL = '/v2';
const replaced = axios.create({ baseURL: '/api' });
Object.assign(replaced.defaults, { baseURL: '/v2' });
const steady = axios.create({ baseURL: '/api' });
steady.defaults.timeout = 1000;

export const bound: Record<string, () => unknown> = {
  restWritten: () => restWritten({ path: '/items', method: 'POST' }),
  restAssigned: () => restAssigned({ path: '/items', method: 'POST' }),
  restMaybe: () => restMaybe({ path: '/items', method: 'POST' }),
  restGiven: () => restGiven({ path: '/items', method: 'POST' }),
  restNamed: () => restNamed({ path: '/items', method: 'POST' }),
  restPath: () => restPath({ path: '/items' }),
  defaulted: () => defaulted({ path: '/items' }),
  restKept: () => restKept({ path: '/items', method: 'POST' }),
  defaultKept: () => defaultKept({ path: '/items' }),
  hoisted: () => hoisted({ path: '/items', method: 'POST' }),
  assigned: () => assigned({ path: '/items' }),
  kept: () => { other(); return kept({ path: '/api/items' }); },
  moved: () => moved.get('/items'),
  replaced: () => replaced.get('/items'),
  steady: () => steady.get('/items'),
};
