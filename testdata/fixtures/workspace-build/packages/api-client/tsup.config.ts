import { defineConfig } from 'tsup';

export default defineConfig({
  entry: { index: 'src/client.ts' },
  format: ['esm', 'cjs'],
  outDir: 'dist',
  dts: false,
  sourcemap: true,
  clean: true,
  splitting: false,
  target: 'es2022',
});
