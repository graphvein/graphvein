import { defineConfig } from 'tsdown';

export default defineConfig({
  entry: [
    'src/index.ts',
    'src/extra.ts',
  ],
  format: ['cjs'],
  platform: 'node',
  dts: false,
  outDir: 'dist',
});
