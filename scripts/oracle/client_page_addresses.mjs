// Builds the frontends of testdata/fixtures/client-page-addresses with the
// bundlers they name, runs every call and prints, as JSON, the method and the
// path a browser would send (TestPageAddressOracle). The argument is a copy
// of the fixture beside a node_modules directory.
import fs from 'node:fs';
import { createRequire } from 'node:module';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const root = fs.realpathSync(process.argv[2]);
const require = createRequire(path.join(root, 'package.json'));
const sent = {};
let current;
let page;

const record = (method, url) => {
  sent[current] = `${method.toUpperCase()} ${new URL(url, new URL(page, 'http://app.test/any/page')).pathname}`;
};
globalThis.fetch = async (url, init) => {
  record(init?.method ?? 'GET', url);
  return { json: async () => ({}) };
};

// The <base href> of one of our own fixture pages, outside its comments.
const withoutComments = (html) => html.split('<!--').map((part, i) => (i === 0 ? part : part.slice(part.indexOf('-->') + 3))).join('');
const baseOf = (file) => withoutComments(fs.readFileSync(path.join(root, file), 'utf8')).match(/<base href="([^"]*)"/)[1];

async function run(file, base) {
  page = base;
  const { calls } = await import(pathToFileURL(file).href);
  for (const [name, call] of Object.entries(calls)) {
    if (name === 'setupMock' || name === 'forTests') continue;
    current = name;
    await call('ID-1', 'ID-1');
  }
}

// axios sends through an adapter that records the final address.
const axios = (await import(pathToFileURL(path.join(root, 'node_modules/axios/index.js')).href)).default;
const adapter = async (config) => {
  record(config.method, axios.getUri(config));
  return { data: {}, status: 200, headers: {}, config };
};

const web = path.join(root, 'web');
const { build } = await import(pathToFileURL(path.join(root, 'node_modules/vite/dist/node/index.js')).href);
await build({
  root: web,
  configFile: path.join(web, 'vite.config.js'),
  logLevel: 'silent',
  build: { outDir: path.join(root, 'out/web'), minify: false, lib: { entry: 'src/main.js', formats: ['es'], fileName: 'main' }, rollupOptions: { external: ['axios'] } },
});
axios.defaults.adapter = adapter;
await run(path.join(root, 'out/web/main.js'), baseOf('web/index.html'));

const webpack = require('webpack');
const config = require(path.join(root, 'old/webpack.config.cjs'));
await new Promise((done, failed) => {
  webpack(
    { ...config, context: path.join(root, 'old'), experiments: { outputModule: true }, output: { path: path.join(root, 'out/old'), filename: 'main.mjs', library: { type: 'module' } } },
    (error, stats) => (error || stats.hasErrors() ? failed(error ?? new Error(stats.toString())) : done()),
  );
});
await run(path.join(root, 'out/old/main.mjs'), '/');

// Angular's builder hands `define` to esbuild. Its HttpClient and inject are
// replaced by ones that record.
const esbuild = require('esbuild');
const workspace = JSON.parse(fs.readFileSync(path.join(root, 'ng/angular.json'), 'utf8'));
const options = workspace.projects.ng.architect.build.options;
const stubs = {
  '@angular/core': 'let made = new Map(); export const inject = (c) => { if (!made.has(c)) made.set(c, new c()); return made.get(c); }; export const Injectable = () => (c) => c;',
  '@angular/common/http': 'export class HttpClient { get(url) { return globalThis.fetch(url); } }',
};
await esbuild.build({
  entryPoints: [path.join(root, 'ng', options.browser)],
  bundle: true,
  format: 'esm',
  define: options.define,
  outfile: path.join(root, 'out/ng/main.mjs'),
  tsconfig: path.join(root, 'ng/tsconfig.json'),
  plugins: [
    {
      name: 'stubs',
      setup(b) {
        b.onResolve({ filter: /^@angular\// }, (a) => ({ path: a.path, namespace: 'stub' }));
        b.onLoad({ filter: /.*/, namespace: 'stub' }, (a) => ({ contents: stubs[a.path] }));
      },
    },
  ],
});
await run(path.join(root, 'out/ng/main.mjs'), baseOf(path.join('ng', options.index)));

process.stdout.write(JSON.stringify(sent));
