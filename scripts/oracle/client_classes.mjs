// Runs the calls and the components of testdata/fixtures/client-classes with
// axios, React and SWR in jsdom and prints, as JSON, the requests each sends
// (TestClientClassOracle). The argument is a copy of the fixture beside a
// node_modules directory.
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const root = fs.realpathSync(process.argv[2]);
const require = createRequire(path.join(root, 'package.json'));
const { JSDOM } = require('jsdom');
const dom = new JSDOM('<!doctype html><div id="root"></div>', { url: 'http://app.test/any/page' });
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
const axios = (await import(pathToFileURL(path.join(root, 'node_modules/axios/index.js')).href)).default;
axios.defaults.adapter = async (config) => {
  record(config.method, axios.getUri(config));
  return { data: 'answer', status: 200, headers: {}, config };
};

// The application with the component under test as its only screen.
fs.writeFileSync(path.join(root, 'web/src/oracle.tsx'), `
export { calls } from './calls';
export * as hooks from './hooks';
export { App } from './App';
`);
const out = path.join(root, 'oracle.mjs');
await require('esbuild').build({
  entryPoints: [path.join(root, 'web/src/oracle.tsx')],
  bundle: true,
  format: 'esm',
  jsx: 'automatic',
  outfile: out,
  external: ['axios', 'react', 'react/jsx-runtime', 'react-dom', 'swr'],
  define: { 'import.meta.env.VITE_ITEMS_URL': '"http://app.test"' },
  plugins: [{
    name: 'screen',
    setup(build) {
      build.onLoad({ filter: /Screen\.tsx$/ }, () => ({ contents: 'export const Screen = () => globalThis.screenUnderTest();', loader: 'tsx' }));
    },
  }],
});
const { calls, hooks, App } = await import(pathToFileURL(out).href);
const { createElement, act } = await import(pathToFileURL(path.join(root, 'node_modules/react/index.js')).href);
const { createRoot } = await import(pathToFileURL(path.join(root, 'node_modules/react-dom/client.js')).href);
const { mutate } = await import(pathToFileURL(path.join(root, 'node_modules/swr/dist/index/index.mjs')).href);

const sent = {};
for (const [name, call] of Object.entries(calls)) {
  requests = [];
  await Promise.resolve(call()).catch(() => {});
  sent[name] = requests;
}

async function render(props, component) {
  requests = [];
  // No answer of an earlier component.
  await mutate(() => true, undefined, { revalidate: false });
  globalThis.screenUnderTest = () => {
    component?.(props);
    return null;
  };
  const element = document.createElement('div');
  document.body.append(element);
  const view = createRoot(element);
  await act(async () => { view.render(createElement(App)); });
  await act(async () => { await new Promise((done) => { setTimeout(done, 20); }); });
  await act(async () => { view.unmount(); });
  // SWR joins equal requests that follow each other closely.
  await new Promise((done) => { setTimeout(done, 2100); });
  return [...new Set(requests)];
}
sent.App = await render({}, null);
for (const [name, component] of Object.entries(hooks)) {
  sent[name] = await render({ id: '7', url: '/api/items' }, component);
  if (/Guarded|Conditional|ProvidedMaybe/.test(name)) sent[`${name} without an id`] = await render({}, component);
}
console.log(JSON.stringify(sent));
process.exit(0);
