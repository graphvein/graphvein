import { defineConfig } from 'tsdown';

const define = { 'process.env.LOGGER': JSON.stringify('false') };

export default defineConfig({
  entry: ['src/index.ts', 'src/query/index.ts'],
  format: ['cjs', 'esm'],
  platform: 'neutral',
  dts: false,
  define,
  hooks: { 'build:done': () => undefined },
});
