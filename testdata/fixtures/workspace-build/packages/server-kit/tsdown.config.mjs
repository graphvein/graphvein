import path from 'node:path';
import { defineConfig } from 'tsdown';

export default defineConfig({
  entry: [
    // A list entry is named by its path under the entries' common folder.
    'src/index.ts',
    'src/sdk.ts',
    'src/worker/run.ts',
  ],
  format: ['cjs'],
  platform: 'node',
  dts: false,
  outDir: 'dist',
  sourcemap: true,
  deps: { neverBundle: (id) => !id.startsWith('.') && !path.isAbsolute(id) },
});
