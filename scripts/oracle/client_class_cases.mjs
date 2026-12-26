// Runs testdata/fixtures/client-class-cases with axios, React and SWR in
// jsdom and prints, as JSON, the requests each call, component and
// application sends (TestClientClassCasesOracle). The argument is a copy of
// the fixture beside a node_modules directory.
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const root = fs.realpathSync(process.argv[2]);
const require = createRequire(path.join(root, 'package.json'));
const { JSDOM } = require('jsdom');
const dom = new JSDOM('<!doctype html><body></body>', { url: 'http://app.test/any/page' });
globalThis.window = dom.window;
globalThis.document = dom.window.document;
globalThis.IS_REACT_ACT_ENVIRONMENT = true;

let requests = [];
const record = (method, url) => {
  requests.push(`${method.toUpperCase()} ${new URL(url, 'http://app.test/any/page').pathname}`);
};
globalThis.fetch = async (url, init) => {
  record(init?.method ?? 'GET', url);
  return { ok: true, json: async () => 'answer' };
};
const load = (file) => import(pathToFileURL(path.join(root, 'node_modules', file)).href);
const axios = (await load('axios/index.js')).default;
axios.defaults.adapter = async (config) => {
  record(config.method, axios.getUri(config));
  return { data: 'answer', status: 200, headers: {}, config };
};
const { createElement, act } = await load('react/index.js');
const { createRoot } = await load('react-dom/client.js');
const { SWRConfig, mutate } = await load('swr/dist/index/index.mjs');

let built = 0;
async function bundle(contents) {
  const outdir = path.join(root, 'out', String(built++));
  await require('esbuild').build({
    stdin: { contents, resolveDir: root, loader: 'tsx' },
    bundle: true,
    splitting: true,
    format: 'esm',
    jsx: 'automatic',
    outdir,
    outExtension: { '.js': '.mjs' },
    external: ['axios', 'react', 'react/jsx-runtime', 'react-dom', 'react-dom/client', 'swr'],
  });
  return pathToFileURL(path.join(outdir, 'stdin.mjs')).href;
}
const settle = () => act(async () => { await new Promise((done) => { setTimeout(done, 40); }); });
const place = () => {
  document.body.innerHTML = '<div id="root"></div>';
  return document.getElementById('root');
};

const sent = {};
const { calls, hooks } = await import(await bundle(`
export { calls } from './web/src/calls';
export * as hooks from './web/src/hooks';
`));
for (const [name, call] of Object.entries(calls)) {
  requests = [];
  await call();
  sent[name] = requests;
}
async function show(name, element) {
  requests = [];
  const view = createRoot(place());
  await act(async () => { view.render(createElement(SWRConfig, { value: { provider: () => new Map() } }, element)); });
  await settle();
  await act(async () => { view.unmount(); });
  sent[name] = requests;
}
for (const [name, component] of Object.entries(hooks)) {
  await show(name, createElement(component, { item: { id: '7' } }));
  await show(`${name} without`, createElement(component, {}));
}
for (const app of fs.readdirSync(path.join(root, 'apps')).sort()) {
  if (app === 'routers') continue;
  // The applications share SWR's cache: no answer and no request of another.
  await mutate(() => true, undefined, { revalidate: false });
  await new Promise((done) => { setTimeout(done, 2100); });
  place();
  requests = [];
  const entry = await bundle(`import './apps/${app}/src/main';`);
  await act(async () => { await import(entry); });
  await settle();
  sent[app] = requests;
}
// Next.js shows a page of each router below that router's own root.
const next = await import(await bundle(`
export { default as App } from './apps/routers/pages/_app';
export { default as Index } from './apps/routers/pages/index';
export { default as Layout } from './apps/routers/app/(site)/layout';
export { default as Page } from './apps/routers/app/(site)/shop/page';
`));
await show('routers/pages', createElement(next.App, { Component: next.Index, pageProps: {} }));
await show('routers/app', createElement(next.Layout, null, createElement(next.Page)));
console.log(JSON.stringify(sent));
process.exit(0);
