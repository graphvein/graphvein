// Runs testdata/fixtures/client-handed-paths with axios, React and SWR in
// jsdom and prints, as JSON, the requests each call and component sends
// (TestHandedPathOracle). The argument is a copy of the fixture beside a
// node_modules directory.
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
  return { ok: true, json: async () => ({ last: true }) };
};
const load = (file) => import(pathToFileURL(path.join(root, 'node_modules', file)).href);
const axios = (await load('axios/index.js')).default;
axios.defaults.adapter = async (config) => {
  record(config.method, axios.getUri(config));
  return { data: 'answer', status: 200, headers: {}, config };
};
const { createElement, act } = await load('react/index.js');
const { createRoot } = await load('react-dom/client.js');

const outfile = path.join(root, 'out', 'all.mjs');
await require('esbuild').build({
  stdin: {
    contents: "export { calls } from './web/src/calls';\nexport * as pages from './web/src/pages';\nexport { SWRConfig } from 'swr';\n",
    resolveDir: root,
    loader: 'tsx',
  },
  bundle: true,
  format: 'esm',
  jsx: 'automatic',
  outfile,
  external: ['axios', 'react', 'react/jsx-runtime', 'react-dom', 'react-dom/client', 'swr', 'swr/infinite'],
});
const { calls, pages, SWRConfig } = await import(pathToFileURL(outfile).href);

const sent = {};
// Only the answer goes to the output.
const print = console.log;
console.log = () => {};
for (const [name, call] of Object.entries(calls)) {
  requests = [];
  await call();
  sent[name] = requests;
}
for (const [name, component] of Object.entries(pages)) {
  requests = [];
  document.body.innerHTML = '<div id="root"></div>';
  const view = createRoot(document.getElementById('root'));
  await act(async () => {
    view.render(createElement(SWRConfig, { value: { provider: () => new Map() } }, createElement(component, { path: '' })));
  });
  await act(async () => { await new Promise((done) => { setTimeout(done, 40); }); });
  await act(async () => { view.unmount(); });
  // SWR may ask for the first page again.
  sent[name] = [...new Set(requests)];
}
print(JSON.stringify(sent));
process.exit(0);
